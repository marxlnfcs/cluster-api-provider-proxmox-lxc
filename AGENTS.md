# AGENTS.md

CAPLXC (Cluster API Provider Proxmox LXC) is derived from CAPMOX and enables declarative management of Kubernetes clusters on Proxmox VE using the Cluster API provider contract. See `go.mod` for dependency versions.

CAPLXC serves and stores infrastructure resources as **v1alpha1** (imported as `infrav1`).

## Repository Structure

- `api/v1alpha1/` — infrastructure API types (ProxmoxLxcCluster, ProxmoxLxcMachine, ProxmoxLxcMachineTemplate, ProxmoxLxcClusterTemplate)
- `cmd/main.go` — controller manager entry point
- `internal/controller/` — reconciliation logic
- `internal/webhook/` — validation and defaulting webhooks
- `internal/service/` — LXC lifecycle services
- `pkg/` — shared packages (proxmox client, scope, ipam)
- `config/` — Kustomize configuration for CRDs, RBAC, webhooks
- `hack/` — helper scripts
- `test/e2e/` — end-to-end tests

## Commands

### Build & Test

```bash
make build                      # Build manager binary
make test                       # Run unit tests
make test WHAT=./pkg/scope/...  # Run tests for specific packages
make lint                       # Run Go vet and Staticcheck
make yamlfmt                    # Format YAML files
make tidy                       # go mod tidy
make tilt-up                    # Start Tilt dev environment in a kind cluster
```

### Code Generation

```bash
make manifests    # Regenerate CRDs, RBAC, webhook manifests
make generate     # Regenerate DeepCopy methods
make mockgen      # Regenerate mocks (configured in .mockery.yaml)
```

### Verification

```bash
make verify           # Verify modules and generated files are up to date
make verify-versions  # Check that version references are consistent across the repo
```

### Shell Scripts

```bash
make lint-sh          # Run ShellCheck on hack/ scripts
make test-sh          # Run ShellSpec tests for hack/ scripts with kcov coverage
```

### Version Bumping

Several dependencies appear in multiple files and must be updated atomically. Use the helper scripts in `hack/` rather than editing files manually:

```bash
bash hack/bump-go.sh 1.26.12 [<digest>] # go.mod and the Dockerfile builder image
hack/bump-capi.sh 1.11.0        # go.mod require+replace, e2e config, test/e2e/data/shared/<contract>/metadata.yaml
hack/bump-k8s.sh 0.33.0         # go.mod k8s.io/{api,apimachinery,client-go}, test/e2e/config KUBERNETES_VERSION, docs --kubernetes-version
```

Each script accepts the version with or without a `v` prefix, prints a line for every file it changes (silent when nothing changes), and runs `go mod tidy` automatically.

## Architecture

### Reconciliation Flow

Controllers (`internal/controller/`) reconcile two custom resources:

- **ProxmoxLxcCluster** — manages cluster-level infrastructure (control plane endpoint, allowed nodes)
- **ProxmoxLxcMachine** — manages individual LXC lifecycle on Proxmox VE

Each controller creates a **Scope** (`pkg/scope/`) bundling the CAPI owner objects, infrastructure CR, Proxmox client, and IPAM helper into a single context object passed through the reconciliation pipeline.

The ProxmoxLxcMachine controller delegates to `internal/service/lxcservice` for full template clones, networking, NoCloud bootstrap, Proxmox tasks, and deletion.

### Proxmox Client Abstraction

`pkg/proxmox/client.go` defines the `Client` interface for all Proxmox API operations. The production implementation lives in `pkg/proxmox/goproxmox/` (wrapping `go-proxmox`). Tests use a mock at `pkg/proxmox/proxmoxtest/`.

### Bootstrap & IPAM

The controller sends Cluster API cloud-config to the owning Proxmox node through host-verified SSH and seeds NoCloud using `pct exec`. IP management uses the Cluster API IPAM contract (`pkg/kubernetes/ipam/`).

## Testing

- Unit tests colocated with source files, using envtest; see `Makefile` for `ENVTEST_K8S_VERSION`
- First `make test` run builds envtest binaries — setup output is not a test failure
- `testify` for assertions, `gomega`/`ginkgo` for BDD-style tests
- Proxmox client mocks generated via `make mockgen` (`.mockery.yaml`)
- E2E tests in `test/e2e/` require a live Proxmox VE instance; run manually in a configured environment

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for contribution guidelines, paying particular attention to the [AI-Assisted Contributions](CONTRIBUTING.md#ai-assisted-contributions) section which covers authorship, transparency, and quality expectations for AI-assisted work.

## Rules

✅ **Always:**
- Run `make manifests generate mockgen` after modifying API types
- Run `make lint verify test` before committing
- When bumping Go, cluster-api, or k8s.io: use `hack/bump-*.sh` instead of editing files manually, then run `make verify-versions`
- Preserve existing `new(expr)` usage where present. With Go 1.26, `new(node)` is valid for values as well, so don't replace it with `ptr.To(...)` just to satisfy older Go assumptions.

⚠️ **Ask before:**
- Removing or renaming fields in v1alpha1 API types

🚫 **Never:**
- Edit files with a `Code generated … DO NOT EDIT` header
- Edit the unmarked outputs of `make manifests` (`config/crd/bases/*.yaml`, `config/rbac/role.yaml`, `config/webhook/manifests.yaml`) or `make crs-*` (`templates/crs/cni/*.yaml`) — regenerate instead
- Edit version-tracked dependencies without the corresponding `hack/bump-*.sh` script

## Environment

See `envfile.example` for development config. Key vars: `PROXMOX_URL`, `PROXMOX_TOKEN`, `PROXMOX_SECRET`, `CAPLXC_LOGLEVEL`.
