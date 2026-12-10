package lxcservice

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	corev1 "k8s.io/api/core/v1"
)

type bootstrapState string

const (
	bootstrapPending bootstrapState = "pending"
	bootstrapRunning bootstrapState = "running"
	bootstrapDone    bootstrapState = "done"
)

// Bootstrapper seeds cloud-init and checks its result inside the container.
type Bootstrapper interface {
	Seed(context.Context, *corev1.Secret, string, int64, string, string, []byte) error
	Status(context.Context, *corev1.Secret, string, int64, string) (bootstrapState, error)
}

// SSHBootstrapper runs pct on the authenticated Proxmox node.
type SSHBootstrapper struct{}

const seedScript = `set -eu
umask 077
seed=/var/lib/cloud/seed/nocloud
marker=$seed/.caplxc-instance
if [ ! -e /etc/cloud/cloud-init.disabled ]; then
    [ "$(cat "$marker" 2>/dev/null || true)" = "$1" ] || exit 17
    cat >/dev/null
    exit 0
fi
install -d -m 0700 "$seed"
tar --no-same-owner -xf - -C "$seed"
printf '%s\n' "$1" > "$marker"
rm /etc/cloud/cloud-init.disabled`

const statusScript = `if [ "$(cat /var/lib/cloud/data/instance-id 2>/dev/null)" != "$1" ]; then
    printf '%s\n' '{"status":"pending"}'
    exit 0
fi
exec cloud-init status --format json`

func (SSHBootstrapper) Seed(ctx context.Context, secret *corev1.Secret, node string, id int64, instance, hostname string, data []byte) error {
	seed, err := seedArchive(instance, hostname, data)
	if err != nil {
		return err
	}
	_, err = runGuest(ctx, secret, node, id, seedScript, instance, seed)
	if err != nil {
		return fmt.Errorf("write NoCloud seed via pct: %w", err)
	}
	return nil
}

func (SSHBootstrapper) Status(ctx context.Context, secret *corev1.Secret, node string, id int64, instance string) (bootstrapState, error) {
	out, err := runGuest(ctx, secret, node, id, statusScript, instance, nil)
	if err != nil {
		return "", fmt.Errorf("check cloud-init via pct: %w", err)
	}
	var result struct {
		Status bootstrapState `json:"status"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return "", errors.New("invalid cloud-init status response")
	}
	switch result.Status {
	case bootstrapDone, bootstrapRunning, bootstrapPending:
		return result.Status, nil
	case "not run", "disabled":
		return bootstrapPending, nil
	default:
		return "", errors.New("cloud-init did not complete successfully; inspect its logs inside the container")
	}
}

func seedArchive(instance, hostname string, data []byte) ([]byte, error) {
	meta, err := json.Marshal(map[string]string{
		"instance-id":    instance,
		"local-hostname": hostname,
		"provider-id":    "proxmox://" + instance,
	})
	if err != nil {
		return nil, err
	}
	var buff bytes.Buffer
	archive := tar.NewWriter(&buff)
	for _, f := range []struct {
		name string
		data []byte
	}{
		{name: "meta-data", data: meta},
		{name: "user-data", data: data},
	} {
		if err := archive.WriteHeader(&tar.Header{Name: f.name, Mode: 0o600, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			return nil, err
		}
		if _, err := archive.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buff.Bytes(), nil
}

func runGuest(ctx context.Context, secret *corev1.Secret, node string, id int64, script, instance string, input []byte) ([]byte, error) {
	config, address, err := sshConfig(secret, node)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	controlConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		return nil, err
	}
	client := ssh.NewClient(controlConn, channels, requests)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	session.Stdin = bytes.NewReader(input)
	var output limitedOutput
	session.Stdout = &output
	// pct receives an integer and fixed commands. The instance ID is quoted
	// separately and the bootstrap data crosses the connection only on stdin.
	command := "pct exec " + strconv.FormatInt(id, 10) + " -- /bin/sh -c " + shellQuote(script) + " sh " + shellQuote(instance)
	if err := session.Run(command); err != nil {
		return nil, err
	}
	return output.data, nil
}

func sshConfig(secret *corev1.Secret, node string) (*ssh.ClientConfig, string, error) {
	hostKeys := secret.Data["known_hosts"]
	if len(hostKeys) == 0 {
		return nil, "", errors.New("bootstrap SSH Secret lacks known_hosts")
	}
	signer, err := ssh.ParsePrivateKey(secret.Data[corev1.SSHAuthPrivateKey])
	if err != nil {
		return nil, "", errors.New("bootstrap SSH Secret lacks a usable ssh-privatekey")
	}
	address := net.JoinHostPort(node, "22")
	if mapping := secret.Data["node-addresses"]; len(mapping) != 0 {
		hosts := map[string]string{}
		if err := json.Unmarshal(mapping, &hosts); err != nil {
			return nil, "", errors.New("bootstrap SSH node-addresses must be a JSON object")
		}
		if override := hosts[node]; override != "" {
			if _, _, err := net.SplitHostPort(override); err != nil {
				return nil, "", errors.New("bootstrap SSH node-addresses entries must be host:port")
			}
			address = override
		}
	}

	file, err := os.CreateTemp("", "caplxc-known-hosts-*")
	if err != nil {
		return nil, "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(hostKeys)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return nil, "", err
	}
	verify, err := knownhosts.New(file.Name())
	if err != nil {
		return nil, "", errors.New("bootstrap SSH known_hosts cannot be parsed")
	}
	user := strings.TrimSpace(string(secret.Data["username"]))
	if user == "" {
		user = "root"
	}
	return &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: verify,
	}, address, nil
}

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "'\"'\"'") + "'"
}

type limitedOutput struct {
	data []byte
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	n := min(len(p), 8192-len(o.data))
	o.data = append(o.data, p[:n]...)
	return len(p), nil
}
