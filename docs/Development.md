# Develop CAPLXC

Use Bash, GNU Make, Go from `go.mod`, Docker and Buildx. For release validation also install Python with PyYAML and jsonschema. Local verification uses the Proxmox API mocks and Kubernetes envtest.

```bash
make manifests generate mockgen
make lint test
make build
docker buildx build --platform linux/amd64 --load -t caplxc:dev .
```

From a clean checkout run `make verify` to check generated sources and manifests, module files and formatting. See the [GitHub automation guide](github.md) for action checks and release builds.

## Source layout

- `internal/controller` connects the Cluster API infrastructure contract to the lifecycle and IPAM code.
- `internal/service/lxcservice` reserves the guest ID, tracks asynchronous Proxmox tasks, manages network settings, and delivers NoCloud data through SSH.
- `pkg/proxmox/goproxmox` adapts the Proxmox LXC API. Update generated mocks with `make mockgen` when the interface changes.

For live provisioning, prepare the [LXC template and credentials](Usage.md) and follow the [end-to-end test setup](../test/e2e/README.md).
