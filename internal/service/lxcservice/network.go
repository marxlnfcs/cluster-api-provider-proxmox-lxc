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

const vipNetworkDevice infrav1.NetName = "net1"

// ValidateSpec checks the subset of the machine API supported by LXC.
func ValidateSpec(spec *infrav1.ProxmoxLxcMachineSpec) error {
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
	if spec.Network == nil || len(spec.Network.NetworkDevices) > 2 || len(spec.Network.VRFs) != 0 {
		return errors.New("LXC supports net0 and an optional net1 for the API VIP, with no VRFs")
	}
	primary := networkDevice(spec.Network, infrav1.DefaultNetworkDevice)
	vip := networkDevice(spec.Network, vipNetworkDevice)
	if primary == nil || (len(spec.Network.NetworkDevices) == 2 && vip == nil) {
		return errors.New("LXC requires net0 and supports only net1 as the second interface")
	}
	for _, device := range spec.Network.NetworkDevices {
		if !nodeOrBridge.MatchString(ptr.Deref(device.Bridge, "")) {
			return errors.New("LXC interfaces require a valid Proxmox bridge")
		}
		if device.Model != nil && *device.Model != "virtio" || device.Queues != nil ||
			len(device.Routes) != 0 || len(device.RoutingPolicy) != 0 {
			return errors.New("LXC uses veth interfaces and supports routes through the net0 IPAM gateway")
		}
	}
	if vip != nil && (len(vip.IPPoolRef) != 0 || ptr.Deref(vip.DefaultIPv4, false) ||
		ptr.Deref(vip.DefaultIPv6, false) || len(vip.DNSServers) != 0) {
		return errors.New("LXC net1 is reserved for the API VIP; configure IPAM and DNS on net0")
	}
	if (spec.LXC.DHCP4 || spec.LXC.DHCP6) && len(primary.IPPoolRef) != 0 {
		return errors.New("DHCP cannot be combined with explicit net0 ipPoolRef entries; use the cluster IPAM pool for the other family")
	}
	return nil
}

func networkDevice(network *infrav1.NetworkSpec, name infrav1.NetName) *infrav1.NetworkDevice {
	for i := range network.NetworkDevices {
		device := &network.NetworkDevices[i]
		if device.Name == name || (name == infrav1.DefaultNetworkDevice && device.Name == "") {
			return device
		}
	}
	return nil
}

type addressSettings struct {
	ipv4, ipv6               infrav1.IPAddressMode
	useIPv4Pool, useIPv6Pool bool
}

func machineAddressSettings(m *scope.MachineScope) addressSettings {
	spec := &m.ProxmoxLxcMachine.Spec
	cluster := &m.InfraCluster.ProxmoxLxcCluster.Spec
	v4, v6 := cluster.IPv4Config, cluster.IPv6Config
	zone := ptr.Deref(spec.Network.Zone, "default")
	if zone != "default" {
		// IPAM pools belong to their zone. Fallback to cluster-wide DHCP or SLAAC.
		if v4.UsesIPAM() {
			v4 = nil
		}
		if v6.UsesIPAM() {
			v6 = nil
		}
		for _, config := range cluster.ZoneConfigs {
			if ptr.Deref(config.Zone, "default") != zone {
				continue
			}
			if config.IPv4Config != nil {
				v4 = config.IPv4Config
			}
			if config.IPv6Config != nil {
				v6 = config.IPv6Config
			}
			break
		}
	}
	device := networkDevice(spec.Network, infrav1.DefaultNetworkDevice)
	ipv4 := addressMode(v4, spec.LXC.DHCP4)
	ipv6 := addressMode(v6, spec.LXC.DHCP6)
	return addressSettings{
		ipv4:        ipv4,
		ipv6:        ipv6,
		useIPv4Pool: v4.UsesIPAM() && (ipv4 == infrav1.IPAddressModeIPAM || (ipv4 == "" && ptr.Deref(device.DefaultIPv4, true))),
		useIPv6Pool: v6.UsesIPAM() && (ipv6 == infrav1.IPAddressModeIPAM || (ipv6 == "" && ptr.Deref(device.DefaultIPv6, true))),
	}
}

func addressMode(config *infrav1.IPConfigSpec, legacyDHCP bool) infrav1.IPAddressMode {
	if config != nil && config.Mode != "" {
		return config.Mode
	}
	if legacyDHCP {
		return infrav1.IPAddressModeDHCP
	}
	return ""
}

func containerOptions(ctx context.Context, m *scope.MachineScope, container *pve.Container, settings addressSettings) (map[string]any, bool, error) {
	spec := &m.ProxmoxLxcMachine.Spec
	device := *networkDevice(spec.Network, infrav1.DefaultNetworkDevice)
	addresses, ready, err := resolveAddresses(ctx, m, device, settings)
	if err != nil || !ready {
		return nil, false, err
	}
	netConfig, err := buildNetwork(device, addresses, settings.ipv6 == infrav1.IPAddressModeDHCP)
	if err != nil {
		return nil, false, err
	}
	options := map[string]any{
		"net0":   retainMAC(netConfig, container.ContainerConfig.Nets["net0"]),
		"digest": container.ContainerConfig.Digest,
		"onboot": 0,
	}
	if vip := networkDevice(spec.Network, vipNetworkDevice); vip != nil {
		// Leave eth1 unnumbered until kube-vip assigns the control-plane VIP.
		vipConfig := append(bridgeSettings("eth1", *vip), "ip=manual", "ip6=manual")
		options["net1"] = retainMAC(strings.Join(vipConfig, ","), container.ContainerConfig.Nets["net1"])
	} else if _, present := container.ContainerConfig.Nets["net1"]; present {
		// Workers can share a source template with control-plane machines.
		options["delete"] = "net1"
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
		dns = m.InfraCluster.ProxmoxLxcCluster.Spec.DNSServers
	}
	if len(dns) > 0 {
		options["nameserver"] = strings.Join(dns, " ")
	}
	return options, true, nil
}

func resolveAddresses(ctx context.Context, m *scope.MachineScope, device infrav1.NetworkDevice, settings addressSettings) ([]ipamv1.IPAddress, bool, error) {
	pools := slices.Clone(device.IPPoolRef)
	if settings.useIPv4Pool || settings.useIPv6Pool {
		clusterPools, err := m.IPAMHelper.GetInClusterPools(ctx, m.ProxmoxLxcMachine)
		if err != nil {
			return nil, false, err
		}
		if settings.useIPv4Pool && clusterPools.IPv4 != nil {
			pools = addPool(pools, clusterPools.IPv4.PoolRef)
		}
		if settings.useIPv6Pool && clusterPools.IPv6 != nil {
			pools = addPool(pools, clusterPools.IPv6.PoolRef)
		}
		if settings.ipv4 == infrav1.IPAddressModeIPAM && clusterPools.IPv4 == nil ||
			settings.ipv6 == infrav1.IPAddressModeIPAM && clusterPools.IPv6 == nil {
			return nil, false, nil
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
		resolution, err := m.IPAMHelper.ResolveIPAddressClaim(ctx, m.ProxmoxLxcMachine, claim)
		if err != nil {
			return nil, false, err
		}
		switch resolution.Status {
		case ipam.ClaimMissing:
			return nil, false, m.IPAMHelper.CreateIPAddressClaim(ctx, m.ProxmoxLxcMachine, claim)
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

func bridgeSettings(guestInterface string, device infrav1.NetworkDevice) []string {
	settings := []string{"name=" + guestInterface, "type=veth", "bridge=" + *device.Bridge}
	if device.VLAN != nil {
		settings = append(settings, fmt.Sprintf("tag=%d", *device.VLAN))
	}
	if mtu := ptr.Deref(device.LinkMTU, ptr.Deref(device.MTU, 0)); mtu > 1 {
		settings = append(settings, fmt.Sprintf("mtu=%d", mtu))
	}
	return settings
}

func buildNetwork(device infrav1.NetworkDevice, addresses []ipamv1.IPAddress, dhcp6 bool) (string, error) {
	settings := bridgeSettings("eth0", device)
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
		ipv6Mode := "auto"
		if dhcp6 {
			ipv6Mode = "dhcp"
		}
		settings = append(settings, "ip6="+ipv6Mode)
	}
	return strings.Join(settings, ","), nil
}

func retainMAC(settings, previous string) string {
	for part := range strings.SplitSeq(previous, ",") {
		if strings.HasPrefix(part, "hwaddr=") {
			return settings + "," + part
		}
	}
	return settings
}

func machineAddresses(ctx context.Context, api proxmox.Client, container *pve.Container, controlPlaneEndpoint string, waitForIPv4, waitForIPv6 bool) ([]clusterv1.MachineAddress, error) {
	guestAddresses, err := api.ContainerAddresses(ctx, container)
	if err != nil {
		return nil, err
	}
	var addresses []clusterv1.MachineAddress
	endpoint, _ := netip.ParseAddr(controlPlaneEndpoint)
	hasOtherAddress := slices.ContainsFunc(guestAddresses, func(addr netip.Addr) bool {
		return addr != endpoint && addr.BitLen() == endpoint.BitLen() && addr.IsGlobalUnicast()
	})
	var hasIPv4, hasIPv6 bool
	for _, addr := range guestAddresses {
		if !addr.IsGlobalUnicast() {
			continue
		}
		if addr != endpoint {
			hasIPv4 = hasIPv4 || addr.Is4()
			hasIPv6 = hasIPv6 || addr.Is6()
		}
		// Prefer a guest address over a shared VIP, but keep the endpoint if
		// this guest is configured to serve the control plane directly.
		if addr != endpoint || !hasOtherAddress {
			addresses = append(addresses, clusterv1.MachineAddress{Type: clusterv1.MachineInternalIP, Address: addr.String()})
		}
	}
	if (waitForIPv4 && !hasIPv4) || (waitForIPv6 && !hasIPv6) {
		return nil, nil
	}
	return addresses, nil
}
