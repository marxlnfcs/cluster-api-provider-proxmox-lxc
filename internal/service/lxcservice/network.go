package lxcservice

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	pve "github.com/luthermonson/go-proxmox"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	ipamv1 "sigs.k8s.io/cluster-api/api/ipam/v1beta2"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/kubernetes/ipam"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/proxmox"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/scope"
)

var nodeOrBridge = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// ValidateSpec checks the subset of the machine API supported by LXC.
func ValidateSpec(spec *infrav1.ProxmoxMachineSpec) error {
	if spec.LXC == nil || spec.LXC.BootstrapSSHSecretRef == "" {
		return errors.New("spec.lxc.bootstrapSSHSecretRef is required for LXC provisioning")
	}
	if !nodeOrBridge.MatchString(ptr.Deref(spec.SourceNode, "")) || ptr.Deref(spec.TemplateID, 0) < 100 || spec.TemplateSelector != nil {
		return errors.New("LXC requires a sourceNode and numeric templateID of an LXC template")
	}
	if spec.LXC.TargetNode != "" && !nodeOrBridge.MatchString(spec.LXC.TargetNode) {
		return errors.New("invalid LXC targetNode")
	}
	if spec.Format != nil || spec.Disks != nil || spec.NumSockets != nil || spec.SnapName != nil ||
		spec.Full != nil && !*spec.Full || spec.VirtualMachineID != nil {
		return errors.New("LXC requires a full clone and uses its template storage layout and container ID")
	}
	if spec.Network == nil || len(spec.Network.NetworkDevices) != 1 || len(spec.Network.VRFs) != 0 {
		return errors.New("LXC requires one net0 network device with no VRFs")
	}
	device := spec.Network.NetworkDevices[0]
	if device.Name != infrav1.DefaultNetworkDevice && device.Name != "" || !nodeOrBridge.MatchString(ptr.Deref(device.Bridge, "")) {
		return errors.New("LXC network device must be net0 with a valid Proxmox bridge")
	}
	if device.Model != nil && *device.Model != "virtio" || device.Queues != nil ||
		len(device.Routes) != 0 || len(device.RoutingPolicy) != 0 {
		return errors.New("LXC uses a veth interface and supports routes through the IPAM gateway")
	}
	return nil
}

func containerOptions(ctx context.Context, m *scope.MachineScope, container *pve.Container) (map[string]any, bool, error) {
	spec := &m.ProxmoxMachine.Spec
	device := spec.Network.NetworkDevices[0]
	addresses, ready, err := resolveAddresses(ctx, m, device)
	if err != nil || !ready {
		return nil, false, err
	}
	netConfig, err := buildNetwork(device, addresses)
	if err != nil {
		return nil, false, err
	}
	options := map[string]any{
		"net0": netConfig,
		// Preserve the freshly cloned MAC address by editing the same interface.
		"digest": container.ContainerConfig.Digest,
		"onboot": 0,
	}
	if mac := networkValue(container.ContainerConfig.Nets["net0"], "hwaddr"); mac != "" {
		options["net0"] = netConfig + ",hwaddr=" + mac
	}
	if spec.NumCores != nil {
		options["cores"] = *spec.NumCores
	}
	if ptr.Deref(spec.MemoryMiB, 0) > 0 {
		options["memory"] = *spec.MemoryMiB
	}
	if len(spec.Tags) > 0 {
		options["tags"] = strings.Join(spec.Tags, ";")
	}
	dns := device.DNSServers
	if len(dns) == 0 {
		dns = m.InfraCluster.ProxmoxCluster.Spec.DNSServers
	}
	if len(dns) > 0 {
		options["nameserver"] = strings.Join(dns, " ")
	}
	return options, true, nil
}

func resolveAddresses(ctx context.Context, m *scope.MachineScope, device infrav1.NetworkDevice) ([]ipamv1.IPAddress, bool, error) {
	pools := slices.Clone(device.IPPoolRef)
	if ptr.Deref(device.DefaultIPv4, true) || ptr.Deref(device.DefaultIPv6, true) {
		clusterPools, err := m.IPAMHelper.GetInClusterPools(ctx, m.ProxmoxMachine)
		if err != nil {
			return nil, false, err
		}
		if ptr.Deref(device.DefaultIPv4, true) && clusterPools.IPv4 != nil {
			pools = addPool(pools, clusterPools.IPv4.PoolRef)
		}
		if ptr.Deref(device.DefaultIPv6, true) && clusterPools.IPv6 != nil {
			pools = addPool(pools, clusterPools.IPv6.PoolRef)
		}
	}
	addresses := make([]ipamv1.IPAddress, 0, len(pools))
	for i, pool := range pools {
		claim := ipam.IPClaimDef{
			PoolRef: pool,
			Device:  infrav1.DefaultNetworkDevice,
			Annotations: map[string]string{
				infrav1.ProxmoxPoolOffsetAnnotation: fmt.Sprint(i),
			},
		}
		resolution, err := m.IPAMHelper.ResolveIPAddressClaim(ctx, m.ProxmoxMachine, claim)
		if err != nil {
			return nil, false, err
		}
		switch resolution.Status {
		case ipam.ClaimMissing:
			return nil, false, m.IPAMHelper.CreateIPAddressClaim(ctx, m.ProxmoxMachine, claim)
		case ipam.ClaimPending:
			return nil, false, nil
		case ipam.ClaimResolved:
			addresses = append(addresses, *resolution.Address)
		default:
			return nil, false, fmt.Errorf("IPAM claim %q is not usable: %s", resolution.ClaimName, resolution.ConflictReason)
		}
	}
	return addresses, true, nil
}

func addPool(pools []corev1.TypedLocalObjectReference, pool corev1.TypedLocalObjectReference) []corev1.TypedLocalObjectReference {
	if !slices.Contains(pools, pool) {
		return append(pools, pool)
	}
	return pools
}

func buildNetwork(device infrav1.NetworkDevice, addresses []ipamv1.IPAddress) (string, error) {
	settings := []string{"name=eth0", "type=veth", "bridge=" + *device.Bridge}
	if device.VLAN != nil {
		settings = append(settings, fmt.Sprintf("tag=%d", *device.VLAN))
	}
	if mtu := ptr.Deref(device.LinkMTU, ptr.Deref(device.MTU, 0)); mtu > 1 {
		settings = append(settings, fmt.Sprintf("mtu=%d", mtu))
	}
	var v4, v6 bool
	for _, address := range addresses {
		addr, err := netip.ParseAddr(address.Spec.Address)
		prefix := netip.PrefixFrom(addr, int(ptr.Deref(address.Spec.Prefix, -1)))
		if err != nil || !prefix.IsValid() {
			return "", fmt.Errorf("IPAM provided an invalid address or prefix")
		}
		ipKey, gatewayKey := "ip", "gw"
		seen := &v4
		if addr.Is6() {
			ipKey, gatewayKey = "ip6", "gw6"
			seen = &v6
		}
		if *seen {
			return "", errors.New("LXC net0 supports one static address per IP family")
		}
		*seen = true
		settings = append(settings, ipKey+"="+prefix.String())
		if address.Spec.Gateway != "" {
			gateway, err := netip.ParseAddr(address.Spec.Gateway)
			if err != nil || gateway.Is6() != addr.Is6() {
				return "", errors.New("IPAM gateway does not match the address family")
			}
			settings = append(settings, gatewayKey+"="+gateway.String())
		}
	}
	if !v4 {
		settings = append(settings, "ip=dhcp")
	}
	if !v6 {
		settings = append(settings, "ip6=auto")
	}
	return strings.Join(settings, ","), nil
}

func networkValue(options, key string) string {
	for part := range strings.SplitSeq(options, ",") {
		if name, value, ok := strings.Cut(part, "="); ok && name == key {
			return value
		}
	}
	return ""
}

func machineAddresses(ctx context.Context, api proxmox.Client, container *pve.Container, controlPlaneEndpoint string) ([]clusterv1.MachineAddress, error) {
	guestAddresses, err := api.ContainerAddresses(ctx, container)
	if err != nil {
		return nil, err
	}
	var addresses []clusterv1.MachineAddress
	endpoint, _ := netip.ParseAddr(controlPlaneEndpoint)
	hasOtherAddress := slices.ContainsFunc(guestAddresses, func(addr netip.Addr) bool {
		return addr != endpoint && addr.BitLen() == endpoint.BitLen() && addr.IsGlobalUnicast()
	})
	for _, addr := range guestAddresses {
		// Prefer a guest address over a shared VIP, but keep the endpoint if
		// this guest is configured to serve the control plane directly.
		if addr.IsGlobalUnicast() && (addr != endpoint || !hasOtherAddress) {
			addresses = append(addresses, clusterv1.MachineAddress{Type: clusterv1.MachineInternalIP, Address: addr.String()})
		}
	}
	return addresses, nil
}
