// Package lxcservice reconciles the Proxmox LXC container lifecycle.
package lxcservice

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	pve "github.com/luthermonson/go-proxmox"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/proxmox"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/scope"
)

// Reconcile provisions a container, supplies its bootstrap data and waits for cloud-init.
func Reconcile(ctx context.Context, m *scope.MachineScope, reader client.Reader, bootstrap Bootstrapper) (bool, error) {
	if err := ValidateSpec(&m.ProxmoxLxcMachine.Spec); err != nil {
		return false, err
	}
	api := m.InfraCluster.ProxmoxClient
	if api == nil {
		return false, errors.New("cannot provision without Proxmox credentials")
	}
	pm := m.ProxmoxLxcMachine
	settings := machineAddressSettings(m)
	if (pm.Status.LXC == nil || !pm.Status.LXC.Configured) &&
		(settings.ipv4 == infrav1.IPAddressModeDHCP || settings.ipv6 == infrav1.IPAddressModeDHCP || settings.ipv6 == infrav1.IPAddressModeSLAAC) &&
		len(networkDevice(pm.Spec.Network, infrav1.DefaultNetworkDevice).IPPoolRef) != 0 {
		return false, errors.New("DHCP and SLAAC cannot be combined with explicit net0 ipPoolRef entries; use the cluster IPAM pool for the other family")
	}
	target := pm.Spec.LXC.TargetNode
	if target == "" {
		target = pm.GetSourceNode()
	}
	for _, allowed := range [][]string{m.InfraCluster.ProxmoxLxcCluster.Spec.AllowedNodes, pm.Spec.AllowedNodes} {
		if len(allowed) != 0 && !slices.Contains(allowed, target) {
			return false, fmt.Errorf("LXC target node %q is outside the configured allowedNodes", target)
		}
	}
	marker := "caplxc:" + string(pm.UID)
	if pm.UID == "" {
		return false, errors.New("the infrastructure machine must have a Kubernetes UID")
	}

	if pm.Status.LXC == nil {
		if _, err := readBootstrapData(ctx, m); err != nil {
			return false, err
		}
		id, err := reserveID(ctx, api, pm.Spec.VMIDRange)
		if err != nil {
			return false, err
		}
		pm.Status.LXC = &infrav1.LXCStatus{ID: id}
		pm.Status.ProxmoxNode = &target
		// Commit the identity before submitting a task with external side effects.
		return false, nil
	}

	pending, err := settleTask(ctx, api, pm)
	if pending || err != nil {
		return false, err
	}

	status := pm.Status.LXC
	guest, err := api.FindGuest(ctx, status.ID)
	if err != nil {
		return false, err
	}
	if guest == nil {
		if status.Configured {
			return false, fmt.Errorf("previously configured LXC container %d is missing", status.ID)
		}
		free, err := api.CheckID(ctx, status.ID)
		if err != nil || !free {
			// PVE has already reserved the ID but the guest may not yet be listed.
			return false, err
		}
		targetOption := target
		if target == pm.GetSourceNode() {
			targetOption = ""
		}
		task, err := api.CloneContainer(ctx, pm.GetSourceNode(), int64(pm.GetTemplateID()), pm.Spec.LXC.AllowPrivileged, pve.ContainerCloneOptions{
			NewID:       int(status.ID),
			Full:        true,
			Hostname:    m.Name(),
			Description: marker,
			Target:      targetOption,
			Storage:     ptr.Deref(pm.Spec.Storage, ""),
			Pool:        ptr.Deref(pm.Spec.Pool, ""),
		})
		return false, recordTask(pm, task, err)
	}

	container, waiting, err := fetchOwnedContainer(ctx, api, guest, marker)
	if waiting || err != nil {
		return false, err
	}
	if container == nil {
		if status.Configured {
			return false, fmt.Errorf("LXC identity %d is occupied by a guest not owned by this machine", status.ID)
		}
		pm.Status.LXC = nil
		return false, nil
	}
	if !pm.Spec.LXC.AllowPrivileged && !bool(container.ContainerConfig.Unprivileged) {
		return false, fmt.Errorf("privileged LXC container %d requires spec.lxc.allowPrivileged", status.ID)
	}
	pm.Status.ProxmoxNode = &container.Node

	if !status.Configured {
		if container.Status != "stopped" {
			return false, fmt.Errorf("LXC container %d must be stopped before initial configuration", status.ID)
		}
		options, ready, err := containerOptions(ctx, m, container, settings)
		if !ready || err != nil {
			return false, err
		}
		if err := api.ConfigureContainer(ctx, container, options); err != nil {
			return false, err
		}
		status.Configured = true
		return false, nil
	}
	if container.Status == "stopped" {
		task, err := api.StartContainer(ctx, container)
		return false, recordTask(pm, task, err)
	}
	if container.Status != "running" {
		return false, nil
	}

	waitForIPv4, waitForIPv6 := pm.Spec.LXC.DHCP4, pm.Spec.LXC.DHCP6
	if !ptr.Deref(pm.Status.Initialization.Provisioned, false) {
		done, err := reconcileBootstrap(ctx, m, reader, api, bootstrap, container)
		if err != nil || !done {
			return false, err
		}
		waitForIPv4 = settings.ipv4 == infrav1.IPAddressModeDHCP
		waitForIPv6 = settings.ipv6 == infrav1.IPAddressModeDHCP
	}

	addresses, err := machineAddresses(ctx, api, container, m.InfraCluster.ProxmoxLxcCluster.Spec.ControlPlaneEndpoint.Host, waitForIPv4, waitForIPv6)
	if err != nil || len(addresses) == 0 {
		return false, err
	}
	m.SetProviderID(string(pm.UID))
	m.SetAddresses(addresses)
	return true, nil
}

func reconcileBootstrap(ctx context.Context, m *scope.MachineScope, reader client.Reader, api proxmox.Client, bootstrap Bootstrapper, container *pve.Container) (bool, error) {
	pm := m.ProxmoxLxcMachine
	status := pm.Status.LXC
	credentials := &corev1.Secret{}
	secretKey := client.ObjectKey{Namespace: pm.Namespace, Name: pm.Spec.LXC.BootstrapSSHSecretRef}
	if err := reader.Get(ctx, secretKey, credentials); err != nil {
		return false, fmt.Errorf("read bootstrap SSH Secret: %w", err)
	}
	instance := string(pm.UID)
	if !ptr.Deref(pm.Status.BootstrapDataProvided, false) {
		data, err := readBootstrapData(ctx, m)
		if err != nil {
			return false, err
		}
		if err := bootstrap.Seed(ctx, credentials, container.Node, status.ID, instance, m.Name(), data); err != nil {
			return false, err
		}
		pm.Status.BootstrapDataProvided = new(true)
		return false, nil
	}

	state, err := bootstrap.Status(ctx, credentials, container.Node, status.ID, instance)
	if err != nil {
		return false, err
	}
	if state == bootstrapDone {
		return true, nil
	}
	if state == bootstrapPending && !status.BootstrapStarted {
		task, err := api.RebootContainer(ctx, container)
		if err := recordTask(pm, task, err); err != nil {
			return false, err
		}
		status.BootstrapStarted = true
	}
	return false, nil
}

func readBootstrapData(ctx context.Context, m *scope.MachineScope) ([]byte, error) {
	secret := &corev1.Secret{}
	if err := m.GetBootstrapSecret(ctx, secret); err != nil {
		return nil, fmt.Errorf("read Cluster API bootstrap data: %w", err)
	}
	if kind := string(secret.Data["format"]); kind != "" && kind != "cloud-config" {
		return nil, fmt.Errorf("LXC bootstrap requires cloud-config data, received %q", kind)
	}
	data := secret.Data["value"]
	if len(data) == 0 {
		return nil, errors.New("the Cluster API bootstrap Secret has an empty value")
	}
	return data, nil
}

func reserveID(ctx context.Context, api proxmox.Client, allocation *infrav1.VMIDRange) (int64, error) {
	if allocation == nil {
		return api.NextID(ctx)
	}
	width := allocation.End - allocation.Start + 1
	if width <= 0 {
		return 0, errors.New("invalid container ID range")
	}
	// Start at a random offset to avoid repeatedly selecting the same ID
	// when multiple Machines are created in a single batch.
	offset := rand.Int64N(width)
	for i := int64(0); i < min(width, 64); i++ {
		id := allocation.Start + (offset+i)%width
		free, err := api.CheckID(ctx, id)
		if err != nil {
			return 0, err
		}
		if free {
			return id, nil
		}
	}
	return 0, errors.New("no available Proxmox ID found in the configured range")
}

// Delete stops and removes an owned container and confirms its ID is gone.
func Delete(ctx context.Context, m *scope.MachineScope) (bool, error) {
	pm := m.ProxmoxLxcMachine
	status := pm.Status.LXC
	if status == nil {
		return true, nil
	}
	api := m.InfraCluster.ProxmoxClient
	if api == nil {
		return false, errors.New("cannot delete without Proxmox credentials")
	}
	pending, err := settleTask(ctx, api, pm)
	if pending || err != nil {
		return false, err
	}
	guest, err := api.FindGuest(ctx, status.ID)
	if err != nil {
		return false, err
	}
	if guest == nil {
		return api.CheckID(ctx, status.ID)
	}
	if pm.UID == "" {
		return false, errors.New("the infrastructure machine must have a Kubernetes UID")
	}
	container, waiting, err := fetchOwnedContainer(ctx, api, guest, "caplxc:"+string(pm.UID))
	if waiting || err != nil {
		return false, err
	}
	if container == nil {
		// An unrelated guest can reuse a previously allocated ID.
		return true, nil
	}

	if container.Status != "stopped" {
		task, err := api.StopContainer(ctx, container)
		return false, recordTask(pm, task, err)
	}
	task, err := api.DeleteContainer(ctx, container)
	return false, recordTask(pm, task, err)
}

func fetchOwnedContainer(ctx context.Context, api proxmox.Client, guest *pve.ClusterResource, marker string) (*pve.Container, bool, error) {
	if guest.Type != "lxc" {
		return nil, false, nil
	}
	container, err := api.GetContainer(ctx, guest.Node, int64(guest.VMID))
	if err != nil {
		return nil, false, err
	}
	if container.ContainerConfig == nil {
		return nil, false, errors.New("missing LXC configuration in the Proxmox response")
	}
	if container.ContainerConfig.Lock != "" {
		return nil, true, nil
	}
	if strings.TrimSpace(container.ContainerConfig.Description) != marker || container.ContainerConfig.Template {
		return nil, false, nil
	}
	return container, false, nil
}

func recordTask(pm *infrav1.ProxmoxLxcMachine, task *pve.Task, err error) error {
	if err != nil {
		return err
	}
	if task == nil || task.UPID == "" {
		return errors.New("missing task ID in the Proxmox response")
	}
	pm.Status.TaskRef = new(string(task.UPID))
	return nil
}

func settleTask(ctx context.Context, api proxmox.Client, pm *infrav1.ProxmoxLxcMachine) (bool, error) {
	if pm.Status.TaskRef == nil {
		return false, nil
	}
	task, err := api.GetTask(ctx, *pm.Status.TaskRef)
	if err != nil {
		return false, err
	}
	if task == nil {
		// Expired task records are recovered by checking the live container,
		// its lock, and the cloud-init state before attempting another action.
		pm.Status.TaskRef = nil
		pm.Status.LXC.BootstrapStarted = false
		return false, nil
	}
	if !task.IsCompleted {
		return true, nil
	}
	pm.Status.TaskRef = nil
	if !task.IsSuccessful {
		if task.Type == "vzreboot" && pm.Status.LXC != nil {
			pm.Status.LXC.BootstrapStarted = false
		}
		return false, fmt.Errorf("task %s failed in Proxmox: %s", task.Type, task.ExitStatus)
	}
	return false, nil
}
