# Changelog

## Unreleased

- Add cluster addressing modes for DHCP, IPAM, and IPv6 SLAAC.

## v0.0.1

- Support Proxmox SDN DHCPv4 and DHCPv6 for LXC clusters without Cluster API IPAM pools.
- Support an optional dedicated bridge for the control-plane VIP on LXC net1.

- Imported the CAPMOX base with its original Apache 2.0 license and attribution.
- Assigned separate CAPLXC provider, namespace and API group identities.
- Publish the LXC infrastructure API as `v1alpha1` for the first release.
- Added GitHub Actions validation, GHCR builds, signed release images, release assets and installation examples.
- Provision and bootstrap unprivileged LXC containers and clean them up through Cluster API. Removed the inherited QEMU lifecycle and VM workload templates.
