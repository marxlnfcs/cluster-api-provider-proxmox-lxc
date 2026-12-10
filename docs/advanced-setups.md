# LXC placement and networking

CAPLXC clones the LXC template on its source node unless `spec.lxc.targetNode` names another node. The target must belong to any `allowedNodes` lists on the cluster and machine. Cross-node placement uses storage accessible from both nodes. Set `spec.storage` and `spec.pool` to override storage and pool at clone time.

CAPLXC configures a single bridged veth, Proxmox `net0` and guest `eth0`. Use the template's `network.networkDevices` to set bridge, VLAN, MTU and DNS. Use the cluster's in-cluster IPAM pool or existing `ipPoolRef` resources to assign at most one static address per family. For families without a static claim, CAPLXC configures IPv4 with DHCP and IPv6 with router advertisements. Make sure the network provides at least one usable global-scope address.

The template determines rootfs size, attached volumes, and permitted LXC features. Machine templates can set CPU cores and memory. Kubernetes runtime requirements vary with the host kernel and CNI. Verify your combination using the [LXC usage guide](Usage.md).
