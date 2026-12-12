package v1alpha1

// LXCSpec configures provisioning from a Proxmox LXC template or stopped container.
type LXCSpec struct {
	// bootstrapSSHSecretRef names a Secret in the machine namespace with the
	// SSH identity and verified host keys for the Proxmox nodes.
	// +kubebuilder:validation:MinLength=1
	BootstrapSSHSecretRef string `json:"bootstrapSSHSecretRef"`

	// allowPrivileged permits cloning and bootstrapping a privileged LXC.
	// The clone inherits its privilege mode from the source. Defaults to false.
	// +optional
	AllowPrivileged bool `json:"allowPrivileged,omitempty"`

	// targetNode optionally overrides the source node as the container's placement.
	// Cross-node clones require storage accessible from both nodes.
	// +kubebuilder:validation:Pattern="^[a-zA-Z0-9][a-zA-Z0-9.-]*$"
	// +optional
	TargetNode string `json:"targetNode,omitempty"`

	// dhcp4 requests a Proxmox DHCPv4 lease on net0 and skips the default IPv4 IPAM pool.
	// When omitted, the container uses IPv4 IPAM when configured and DHCPv4 otherwise.
	// +optional
	DHCP4 bool `json:"dhcp4,omitempty"`

	// dhcp6 requests a Proxmox DHCPv6 lease on net0 and skips the default IPv6 IPAM pool.
	// When omitted, the container uses IPv6 IPAM when configured and SLAAC otherwise.
	// +optional
	DHCP6 bool `json:"dhcp6,omitempty"`
}

// LXCStatus records the allocated container identity and completed setup steps.
type LXCStatus struct {
	// id is the reserved Proxmox container ID.
	// +kubebuilder:validation:Minimum=100
	// +kubebuilder:validation:Maximum=999999999
	ID int64 `json:"id"`

	// configured records that the container's Proxmox settings were applied.
	// +optional
	Configured bool `json:"configured,omitempty"`

	// bootstrapStarted records that the seeded container has been asked to boot
	// with cloud-init enabled.
	// +optional
	BootstrapStarted bool `json:"bootstrapStarted,omitempty"`
}
