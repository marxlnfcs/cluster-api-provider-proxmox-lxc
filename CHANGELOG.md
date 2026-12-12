# Changelog

## v0.0.1

- Allow full clones and bootstrap of privileged LXCs with the per-machine `lxc.allowPrivileged` opt-in.

- Support stopped, unprivileged LXC containers as sources for full clones.
- Use `ProxmoxLxc…` resource kinds in the standard `infrastructure.cluster.x-k8s.io` API group.
- Add cluster addressing modes for DHCP, IPAM, and IPv6 SLAAC.
- Support Proxmox SDN DHCPv4 and DHCPv6 for LXC clusters without Cluster API IPAM pools.
- Support an optional dedicated bridge for the control-plane VIP on LXC net1.

- Imported the CAPMOX base with its original Apache 2.0 license and attribution.
- Assigned separate CAPLXC provider, namespace and infrastructure resource identities.
- Publish the LXC infrastructure API as `v1alpha1` for the first release.
- Added GitHub Actions validation, GHCR builds, signed release images, release assets and installation examples.
- Provision and bootstrap unprivileged LXC containers and clean them up through Cluster API. Removed the inherited QEMU lifecycle and VM workload templates.
