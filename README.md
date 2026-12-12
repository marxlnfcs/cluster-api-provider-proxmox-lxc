# Cluster API Provider Proxmox LXC (CAPLXC)

[![CI](https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/actions/workflows/ci.yaml)

> CAPLXC is an experimental side project for trying out AI-assisted development and playing around with Proxmox LXC and Cluster API. Use it in a test environment.

CAPLXC is a Cluster API infrastructure provider forked from CAPMOX. It provisions unprivileged Proxmox LXC containers, bootstraps Kubernetes through cloud-init, and cleans up containers when their Cluster API Machines are deleted.

The provider uses the name `proxmox-lxc` and namespace `caplxc-system`. It serves `ProxmoxLxcCluster`, `ProxmoxLxcMachine`, and their template kinds under `infrastructure.cluster.x-k8s.io/v1alpha1`. It targets the Cluster API `v1beta2` contract. The source and tooling pin Cluster API `v1.12.11`, and the Operator example targets `v0.30.1`.

- [Install, upgrade or remove the provider](docs/installation.md)
- [Build, test and develop locally](docs/Development.md)
- [GitHub Actions, GHCR and releases](docs/github.md)
- [Security policy](SECURITY.md)

CAPLXC is derived from the [Cluster API Provider for Proxmox VE (CAPMOX)](https://github.com/ionos-cloud/cluster-api-provider-proxmox) by IONOS Cloud and upstream contributors. The source, images and release assets preserve the [Apache 2.0 license](LICENSE) and [attribution](NOTICE).
