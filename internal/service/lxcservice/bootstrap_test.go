package lxcservice

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	corev1 "k8s.io/api/core/v1"
)

func TestSSHConfigVerifiesConfiguredNode(t *testing.T) {
	hostPublic, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	hostKey, err := ssh.NewPublicKey(hostPublic)
	require.NoError(t, err)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyFile, err := ssh.MarshalPrivateKey(private, "test")
	require.NoError(t, err)
	const address = "pve.example.net:2222"

	secret := &corev1.Secret{Data: map[string][]byte{
		corev1.SSHAuthPrivateKey: pem.EncodeToMemory(keyFile),
		"known_hosts":            []byte(knownhosts.Line([]string{address}, hostKey) + "\n"),
		"node-addresses":         []byte(`{"pve":"pve.example.net:2222"}`),
	}}
	config, actual, err := sshConfig(secret, "pve")
	require.NoError(t, err)
	require.Equal(t, address, actual)
	require.Equal(t, "root", config.User)
	remoteAddr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 2222}
	require.NoError(t, config.HostKeyCallback(address, remoteAddr, hostKey))

	untrustedPublic, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	untrustedKey, err := ssh.NewPublicKey(untrustedPublic)
	require.NoError(t, err)
	require.Error(t, config.HostKeyCallback(address, remoteAddr, untrustedKey))
}
