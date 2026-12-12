/*
Copyright 2023-2026 IONOS Cloud.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package goproxmox

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-logr/logr"
	pve "github.com/luthermonson/go-proxmox"

	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/proxmox"
)

var _ proxmox.Client = &APIClient{}

// APIClient wraps the Proxmox API for LXC operations.
type APIClient struct {
	*pve.Client
}

// NewAPIClient validates the connection before returning a client.
func NewAPIClient(ctx context.Context, logger logr.Logger, baseURL string, options ...pve.Option) (*APIClient, error) {
	apiURL, err := url.JoinPath(baseURL, "api2", "json")
	if err != nil {
		return nil, fmt.Errorf("invalid Proxmox base URL: %w", err)
	}

	options = append(options, pve.WithLogger(proxmox.Logger{}))
	api := pve.NewClient(apiURL, options...)
	version, err := api.Version(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to initialize Proxmox API client: %w", err)
	}
	logger.Info("Proxmox client initialized", "version", version.Release)
	return &APIClient{Client: api}, nil
}

// NextID returns a free guest ID suggested by the Proxmox cluster.
func (c *APIClient) NextID(ctx context.Context) (int64, error) {
	var id string
	if err := c.Get(ctx, "/cluster/nextid", &id); err != nil {
		return 0, err
	}
	return strconv.ParseInt(id, 10, 64)
}

// CheckID checks the cluster's current reservation state for a guest ID.
func (c *APIClient) CheckID(ctx context.Context, id int64) (bool, error) {
	var next string
	err := c.Get(ctx, fmt.Sprintf("/cluster/nextid?vmid=%d", id), &next)
	if err != nil && strings.Contains(err.Error(), fmt.Sprintf("VM %d already exists", id)) {
		return false, nil
	}
	return err == nil, err
}

// FindGuest looks up the guest ID across all nodes and guest types.
func (c *APIClient) FindGuest(ctx context.Context, id int64) (*pve.ClusterResource, error) {
	var guests pve.ClusterResources
	if err := c.Get(ctx, "/cluster/resources?type=vm", &guests); err != nil {
		return nil, err
	}
	for _, guest := range guests {
		if guest.VMID == uint64(id) {
			return guest, nil
		}
	}
	return nil, nil
}

// GetContainer reads the current state and configuration of an LXC container.
func (c *APIClient) GetContainer(ctx context.Context, node string, id int64) (*pve.Container, error) {
	pveNode, err := c.Node(ctx, node)
	if err != nil {
		return nil, err
	}
	return pveNode.Container(ctx, int(id))
}

// CloneContainer makes a full clone of an LXC source.
func (c *APIClient) CloneContainer(ctx context.Context, source string, sourceID int64, allowPrivileged bool, options pve.ContainerCloneOptions) (*pve.Task, error) {
	container, err := c.GetContainer(ctx, source, sourceID)
	if err != nil {
		return nil, err
	}
	if container.ContainerConfig == nil {
		return nil, fmt.Errorf("missing LXC configuration for source %s/%d", source, sourceID)
	}
	if !allowPrivileged && !bool(container.ContainerConfig.Unprivileged) {
		return nil, fmt.Errorf("privileged LXC source %s/%d requires spec.lxc.allowPrivileged", source, sourceID)
	}
	if !container.ContainerConfig.Template && container.Status != "stopped" {
		return nil, fmt.Errorf("source %s/%d must be stopped before cloning (current status: %q)", source, sourceID, container.Status)
	}
	for name := range container.ContainerConfig.Nets {
		if name != "net0" && name != "net1" {
			return nil, fmt.Errorf("source %s/%d has an unsupported interface %q; keep only net0 and optional net1 on the LXC source", source, sourceID, name)
		}
	}
	options.Full = true
	_, task, err := container.Clone(ctx, &options)
	return task, err
}

// ConfigureContainer changes a stopped container's settings.
func (c *APIClient) ConfigureContainer(ctx context.Context, container *pve.Container, options map[string]any) error {
	return c.Put(ctx, fmt.Sprintf("/nodes/%s/lxc/%d/config", container.Node, container.VMID), options, nil)
}

// StartContainer starts an LXC container.
func (c *APIClient) StartContainer(ctx context.Context, container *pve.Container) (*pve.Task, error) {
	return container.Start(ctx)
}

// RebootContainer reboots an LXC container.
func (c *APIClient) RebootContainer(ctx context.Context, container *pve.Container) (*pve.Task, error) {
	return container.Reboot(ctx)
}

// StopContainer stops an LXC container before deletion.
func (c *APIClient) StopContainer(ctx context.Context, container *pve.Container) (*pve.Task, error) {
	return container.Stop(ctx)
}

// DeleteContainer removes an LXC container and its managed volumes.
func (c *APIClient) DeleteContainer(ctx context.Context, container *pve.Container) (*pve.Task, error) {
	return container.Delete(ctx, nil)
}

// ContainerAddresses returns node addresses on eth0. The API VIP can use eth1.
func (c *APIClient) ContainerAddresses(ctx context.Context, container *pve.Container) ([]netip.Addr, error) {
	var interfaces []struct {
		Name      string
		Inet      string
		Inet6     string
		Addresses []struct {
			Address string `json:"ip-address"`
		} `json:"ip-addresses"`
	}
	if err := c.Get(ctx, fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", container.Node, container.VMID), &interfaces); err != nil {
		return nil, err
	}
	var addresses []netip.Addr
	for _, iface := range interfaces {
		if iface.Name != "eth0" {
			continue
		}
		for _, raw := range iface.Addresses {
			if address, err := netip.ParseAddr(raw.Address); err == nil {
				addresses = append(addresses, address)
			}
		}
		if len(iface.Addresses) == 0 {
			for _, raw := range []string{iface.Inet, iface.Inet6} {
				value, _, _ := strings.Cut(raw, "/")
				if address, err := netip.ParseAddr(value); err == nil {
					addresses = append(addresses, address)
				}
			}
		}
	}
	return addresses, nil
}

// GetTask reads the current state of a Proxmox task.
func (c *APIClient) GetTask(ctx context.Context, upID string) (*pve.Task, error) {
	task := pve.NewTask(pve.UPID(upID), c.Client)
	if err := task.Ping(ctx); err != nil {
		if pve.IsNotFound(err) || strings.Contains(err.Error(), "no such task") {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot get Proxmox task %s: %w", upID, err)
	}
	return task, nil
}
