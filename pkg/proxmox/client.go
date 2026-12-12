/*
Copyright 2023-2025 IONOS Cloud.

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

// Package proxmox defines the Proxmox operations used by CAPLXC.
package proxmox

import (
	"context"
	"net/netip"

	pve "github.com/luthermonson/go-proxmox"
)

// Client provides the Proxmox container operations used by the controllers.
type Client interface {
	NextID(ctx context.Context) (int64, error)
	CheckID(ctx context.Context, id int64) (bool, error)
	FindGuest(ctx context.Context, id int64) (*pve.ClusterResource, error)
	GetContainer(ctx context.Context, node string, id int64) (*pve.Container, error)
	CloneContainer(ctx context.Context, source string, sourceID int64, allowPrivileged bool, options pve.ContainerCloneOptions) (*pve.Task, error)
	ConfigureContainer(ctx context.Context, container *pve.Container, options map[string]any) error
	StartContainer(ctx context.Context, container *pve.Container) (*pve.Task, error)
	RebootContainer(ctx context.Context, container *pve.Container) (*pve.Task, error)
	StopContainer(ctx context.Context, container *pve.Container) (*pve.Task, error)
	DeleteContainer(ctx context.Context, container *pve.Container) (*pve.Task, error)
	ContainerAddresses(ctx context.Context, container *pve.Container) ([]netip.Addr, error)
	// GetTask returns nil when the Proxmox task record has expired.
	GetTask(ctx context.Context, upID string) (*pve.Task, error)
}
