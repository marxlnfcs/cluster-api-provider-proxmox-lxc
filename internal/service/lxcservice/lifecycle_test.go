package lxcservice

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"testing"

	pve "github.com/luthermonson/go-proxmox"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	ipamv1 "sigs.k8s.io/cluster-api/api/ipam/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/kubernetes/ipam"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/proxmox/proxmoxtest"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/scope"
)

const instanceID = "9a7e3999-e129-4dde-9e4e-987bd712ceae"

type testBootstrap struct {
	seeds  int
	result bootstrapState
}

func (b *testBootstrap) Seed(_ context.Context, _ *corev1.Secret, _ string, _ int64, _, _ string, _ []byte) error {
	b.seeds++
	return nil
}

func (b *testBootstrap) Status(_ context.Context, _ *corev1.Secret, _ string, _ int64, _ string) (bootstrapState, error) {
	return b.result, nil
}

func lxcMachine() *infrav1.ProxmoxLxcMachine {
	p := &infrav1.ProxmoxLxcMachine{
		ObjectMeta: metav1.ObjectMeta{Name: "guest-1", Namespace: "default", UID: instanceID},
		Spec: infrav1.ProxmoxLxcMachineSpec{
			LXC: &infrav1.LXCSpec{BootstrapSSHSecretRef: "node-ssh"},
			Network: &infrav1.NetworkSpec{
				NetworkDevices: []infrav1.NetworkDevice{{
					Name: "net0", Bridge: new("vmbr0"), DefaultIPv4: new(false), DefaultIPv6: new(false),
				}},
			},
		},
	}
	p.Spec.SourceNode = new("pve")
	p.Spec.TemplateID = new(int32(9000))
	return p
}

func TestMachineAddressSettings(t *testing.T) {
	machine := lxcMachine()
	machine.Spec.LXC.DHCP6 = true
	cluster := &infrav1.ProxmoxLxcCluster{Spec: infrav1.ProxmoxLxcClusterSpec{
		IPv4Config: &infrav1.IPConfigSpec{Mode: infrav1.IPAddressModeIPAM},
		IPv6Config: &infrav1.IPConfigSpec{Mode: infrav1.IPAddressModeSLAAC},
		ZoneConfigs: []infrav1.ZoneConfigSpec{{
			Zone:       new("zone-a"),
			IPv4Config: &infrav1.IPConfigSpec{Mode: infrav1.IPAddressModeDHCP},
		}},
	}}
	m := &scope.MachineScope{ProxmoxLxcMachine: machine, InfraCluster: &scope.ClusterScope{ProxmoxLxcCluster: cluster}}

	require.Equal(t, addressSettings{
		ipv4: infrav1.IPAddressModeIPAM, ipv6: infrav1.IPAddressModeSLAAC, useIPv4Pool: true,
	}, machineAddressSettings(m))
	machine.Spec.Network.Zone = new("zone-a")
	require.Equal(t, addressSettings{
		ipv4: infrav1.IPAddressModeDHCP, ipv6: infrav1.IPAddressModeSLAAC,
	}, machineAddressSettings(m))
	cluster.Spec.IPv6Config = nil
	require.Equal(t, infrav1.IPAddressModeDHCP, machineAddressSettings(m).ipv6)
}

func TestReconcileLXC(t *testing.T) {
	t.Run("unprivileged", func(t *testing.T) {
		testReconcileLXC(t, true)
	})
	t.Run("privileged", func(t *testing.T) {
		testReconcileLXC(t, false)
	})
}

func testReconcileLXC(t *testing.T, unprivileged bool) {
	t.Helper()
	ctx := context.Background()
	p := lxcMachine()
	p.Spec.LXC.AllowPrivileged = !unprivileged
	p.Spec.Network.NetworkDevices = []infrav1.NetworkDevice{
		{Name: "net1", Bridge: new("vmbr0")},
		{Name: "net0", Bridge: new("dhcp")},
	}
	api := proxmoxtest.NewMockClient(t)
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, infrav1.AddToScheme(scheme))
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "node-ssh", Namespace: p.Namespace}},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "bootstrap", Namespace: p.Namespace},
			Data:       map[string][]byte{"format": []byte("cloud-config"), "value": []byte("#cloud-config\n")},
		},
	).Build()
	cluster := &scope.ClusterScope{ProxmoxClient: api, ProxmoxLxcCluster: &infrav1.ProxmoxLxcCluster{}}
	cluster.ProxmoxLxcCluster.Spec.IPv4Config = &infrav1.IPConfigSpec{Mode: infrav1.IPAddressModeDHCP}
	cluster.ProxmoxLxcCluster.Spec.IPv6Config = &infrav1.IPConfigSpec{Mode: infrav1.IPAddressModeDHCP}
	cluster.ProxmoxLxcCluster.Spec.ControlPlaneEndpoint.Host = "192.0.2.9"
	m, err := scope.NewMachineScope(scope.MachineScopeParams{
		Client: reader, APIReader: reader, Cluster: &clusterv1.Cluster{}, ProxmoxLxcMachine: p, InfraCluster: cluster,
		Machine:    &clusterv1.Machine{Spec: clusterv1.MachineSpec{Bootstrap: clusterv1.Bootstrap{DataSecretName: new("bootstrap")}}},
		IPAMHelper: ipam.NewHelper(reader, cluster.ProxmoxLxcCluster),
	})
	require.NoError(t, err)
	bootstrap := &testBootstrap{}
	step := func(expected bool) {
		t.Helper()
		ready, err := Reconcile(ctx, m, reader, bootstrap)
		require.NoError(t, err)
		require.Equal(t, expected, ready)
	}

	api.EXPECT().NextID(ctx).Return(300, nil).Once()
	step(false)
	require.EqualValues(t, 300, p.Status.LXC.ID)

	api.EXPECT().FindGuest(ctx, int64(300)).Return(nil, nil).Once()
	api.EXPECT().CheckID(ctx, int64(300)).Return(true, nil).Once()
	api.EXPECT().CloneContainer(ctx, "pve", int64(9000), p.Spec.LXC.AllowPrivileged, pve.ContainerCloneOptions{
		NewID: 300, Full: true, Hostname: "guest-1", Description: "caplxc:" + instanceID,
	}).Return(&pve.Task{UPID: "clone"}, nil).Once()
	step(false)
	require.Equal(t, "clone", *p.Status.TaskRef)

	api.EXPECT().GetTask(ctx, "clone").Return(&pve.Task{IsRunning: true}, nil).Once()
	step(false)
	require.False(t, p.Status.LXC.Configured)

	guest := &pve.ClusterResource{Type: "lxc", Node: "pve", VMID: 300}
	container := &pve.Container{
		Node: "pve", Status: "stopped",
		ContainerConfig: &pve.ContainerConfig{Description: "caplxc:" + instanceID, Unprivileged: pve.IntOrBool(unprivileged)},
	}
	api.EXPECT().FindGuest(ctx, int64(300)).Return(guest, nil)
	api.EXPECT().GetContainer(ctx, "pve", int64(300)).Return(container, nil)
	api.EXPECT().GetTask(ctx, "clone").Return(&pve.Task{IsCompleted: true, IsSuccessful: true}, nil).Once()
	if !unprivileged {
		p.Spec.LXC.AllowPrivileged = false
		ready, err := Reconcile(ctx, m, reader, bootstrap)
		require.ErrorContains(t, err, "requires spec.lxc.allowPrivileged")
		require.False(t, ready)
		p.Spec.LXC.AllowPrivileged = true
	}
	api.EXPECT().ConfigureContainer(ctx, container, mock.MatchedBy(func(options map[string]any) bool {
		return options["net0"] == "name=eth0,type=veth,bridge=dhcp,ip=dhcp,ip6=dhcp" &&
			options["net1"] == "name=eth1,type=veth,bridge=vmbr0,ip=manual,ip6=manual"
	})).Return(nil).Once()
	step(false)
	require.True(t, p.Status.LXC.Configured)

	api.EXPECT().StartContainer(ctx, container).Return(&pve.Task{UPID: "start"}, nil).Once()
	step(false)

	container.Status = "running"
	api.EXPECT().GetTask(ctx, "start").Return(&pve.Task{IsCompleted: true, IsSuccessful: true}, nil).Once()
	step(false)
	require.Equal(t, 1, bootstrap.seeds)

	bootstrap.result = bootstrapPending
	api.EXPECT().RebootContainer(ctx, container).Return(&pve.Task{UPID: "restart"}, nil).Once()
	step(false)
	require.True(t, p.Status.LXC.BootstrapStarted)

	api.EXPECT().GetTask(ctx, "restart").Return(&pve.Task{IsCompleted: true, IsSuccessful: true}, nil).Once()
	bootstrap.result = bootstrapRunning
	step(false)

	bootstrap.result = bootstrapDone
	api.EXPECT().ContainerAddresses(ctx, container).Return([]netip.Addr{
		netip.MustParseAddr("192.0.2.9"),
		netip.MustParseAddr("192.0.2.10"),
		netip.MustParseAddr("fe80::a"),
	}, nil).Once()
	step(false)
	require.Empty(t, p.Spec.ProviderID)

	api.EXPECT().ContainerAddresses(ctx, container).Return([]netip.Addr{
		netip.MustParseAddr("192.0.2.9"),
		netip.MustParseAddr("192.0.2.10"),
		netip.MustParseAddr("fd00::10"),
	}, nil).Once()
	step(true)
	require.Equal(t, "proxmox://"+instanceID, p.Spec.ProviderID)
	require.Equal(t, []clusterv1.MachineAddress{
		{Type: clusterv1.MachineInternalIP, Address: "192.0.2.10"},
		{Type: clusterv1.MachineInternalIP, Address: "fd00::10"},
	}, p.Status.Addresses)
	require.Equal(t, 1, bootstrap.seeds)
}

func TestDeleteOnlyActsOnOwnedLXC(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []string{"qemu", "lxc", "reserved"} {
		t.Run(kind, func(t *testing.T) {
			p := lxcMachine()
			p.Status.LXC = &infrav1.LXCStatus{ID: 300}
			api := proxmoxtest.NewMockClient(t)
			m := &scope.MachineScope{
				ProxmoxLxcMachine: p,
				InfraCluster:      &scope.ClusterScope{ProxmoxClient: api},
			}
			if kind == "reserved" {
				api.EXPECT().FindGuest(ctx, int64(300)).Return(nil, nil).Once()
				api.EXPECT().CheckID(ctx, int64(300)).Return(false, nil).Once()
			} else {
				api.EXPECT().FindGuest(ctx, int64(300)).Return(&pve.ClusterResource{Type: kind, Node: "pve", VMID: 300}, nil).Once()
			}
			if kind == "lxc" {
				api.EXPECT().GetContainer(ctx, "pve", int64(300)).Return(&pve.Container{
					ContainerConfig: &pve.ContainerConfig{Description: "someone else's container"},
				}, nil).Once()
			}
			deleted, err := Delete(ctx, m)
			require.NoError(t, err)
			require.Equal(t, kind != "reserved", deleted)
		})
	}
}

func TestDeleteWaitsForStopAndDestroy(t *testing.T) {
	ctx := context.Background()
	p := lxcMachine()
	p.Status.LXC = &infrav1.LXCStatus{ID: 300}
	api := proxmoxtest.NewMockClient(t)
	m := &scope.MachineScope{ProxmoxLxcMachine: p, InfraCluster: &scope.ClusterScope{ProxmoxClient: api}}
	guest := &pve.ClusterResource{Type: "lxc", Node: "pve", VMID: 300}
	container := &pve.Container{
		Node: "pve", Status: "running",
		ContainerConfig: &pve.ContainerConfig{Description: "caplxc:" + instanceID, Unprivileged: true},
	}
	api.EXPECT().FindGuest(ctx, int64(300)).Return(guest, nil).Twice()
	api.EXPECT().GetContainer(ctx, "pve", int64(300)).Return(container, nil).Twice()
	api.EXPECT().StopContainer(ctx, container).Return(&pve.Task{UPID: "stop"}, nil).Once()
	deleted, err := Delete(ctx, m)
	require.NoError(t, err)
	require.False(t, deleted)

	container.Status = "stopped"
	api.EXPECT().GetTask(ctx, "stop").Return(&pve.Task{IsCompleted: true, IsSuccessful: true}, nil).Once()
	api.EXPECT().DeleteContainer(ctx, container).Return(&pve.Task{UPID: "destroy"}, nil).Once()
	deleted, err = Delete(ctx, m)
	require.NoError(t, err)
	require.False(t, deleted)

	api.EXPECT().GetTask(ctx, "destroy").Return(&pve.Task{IsCompleted: true, IsSuccessful: true}, nil).Once()
	api.EXPECT().FindGuest(ctx, int64(300)).Return(nil, nil).Once()
	api.EXPECT().CheckID(ctx, int64(300)).Return(true, nil).Once()
	deleted, err = Delete(ctx, m)
	require.NoError(t, err)
	require.True(t, deleted)
}

func TestSeedArchive(t *testing.T) {
	bootstrap := []byte("#cloud-config\nruncmd: []\n")
	data, err := seedArchive(instanceID, "guest-1", bootstrap)
	require.NoError(t, err)
	archive := tar.NewReader(bytes.NewReader(data))
	meta, err := archive.Next()
	require.NoError(t, err)
	require.Equal(t, "meta-data", meta.Name)
	require.EqualValues(t, 0o600, meta.Mode)
	var metadata map[string]string
	require.NoError(t, json.NewDecoder(archive).Decode(&metadata))
	require.Equal(t, instanceID, metadata["instance-id"])
	require.Equal(t, "proxmox://"+instanceID, metadata["provider-id"])
	userData, err := archive.Next()
	require.NoError(t, err)
	require.Equal(t, "user-data", userData.Name)
	require.EqualValues(t, 0o600, userData.Mode)
	actual, err := io.ReadAll(archive)
	require.NoError(t, err)
	require.Equal(t, bootstrap, actual)
}

func TestBuildNetwork(t *testing.T) {
	v4 := ipamv1.IPAddress{Spec: ipamv1.IPAddressSpec{Address: "192.0.2.8", Prefix: new(int32(24)), Gateway: "192.0.2.1"}}
	v6 := ipamv1.IPAddress{Spec: ipamv1.IPAddressSpec{Address: "2001:db8::8", Prefix: new(int32(64)), Gateway: "2001:db8::1"}}
	device := infrav1.NetworkDevice{Bridge: new("vmbr0"), VLAN: new(int32(50))}
	network, err := buildNetwork(device, []ipamv1.IPAddress{v4, v6}, false)
	require.NoError(t, err)
	require.Equal(t, "name=eth0,type=veth,bridge=vmbr0,tag=50,ip=192.0.2.8/24,gw=192.0.2.1,ip6=2001:db8::8/64,gw6=2001:db8::1", network)
	_, err = buildNetwork(device, []ipamv1.IPAddress{v4, v4}, false)
	require.Error(t, err)

	network, err = buildNetwork(device, []ipamv1.IPAddress{v4}, true)
	require.NoError(t, err)
	require.Equal(t, "name=eth0,type=veth,bridge=vmbr0,tag=50,ip=192.0.2.8/24,gw=192.0.2.1,ip6=dhcp", network)

	network, err = buildNetwork(device, nil, false)
	require.NoError(t, err)
	require.Equal(t, "name=eth0,type=veth,bridge=vmbr0,tag=50,ip=dhcp,ip6=auto", network)
}

func TestContainerOptionsRemovesInheritedVIPInterface(t *testing.T) {
	machine := lxcMachine()
	machine.Spec.Network.NetworkDevices[0].DefaultIPv4 = nil
	machine.Spec.Network.NetworkDevices[0].DefaultIPv6 = nil
	m := &scope.MachineScope{
		ProxmoxLxcMachine: machine,
		InfraCluster:      &scope.ClusterScope{ProxmoxLxcCluster: &infrav1.ProxmoxLxcCluster{}},
	}
	container := &pve.Container{
		ContainerConfig: &pve.ContainerConfig{Nets: map[string]string{
			"net0": "hwaddr=02:00:00:00:00:10",
			"net1": "ip=192.0.2.10/24",
		}},
	}

	options, ready, err := containerOptions(t.Context(), m, container, machineAddressSettings(m))
	require.NoError(t, err)
	require.True(t, ready)
	require.Equal(t, "net1", options["delete"])
	require.Equal(t, "name=eth0,type=veth,bridge=vmbr0,ip=dhcp,ip6=auto,hwaddr=02:00:00:00:00:10", options["net0"])
}
