# GitHub automation and releases

## Workflows

| Workflow | Triggers | Checks and outputs |
| --- | --- | --- |
| CI | Pull requests, `main`, manual runs, and candidate releases | Go format, dependencies, Staticcheck, generated Go, CRDs and RBAC, unit/controller tests and mocked Proxmox LXC API tests, coverage, controller build, release and installation manifests |
| Build | Pull requests, `main`, and manual runs | Builds and scans an amd64 image. Trusted `main` runs publish an amd64 and arm64 OCI index |
| Security | Pull requests, `main`, weekly, manual runs, and candidate releases | Reachable Go vulnerabilities and Git history secret scanning |
| Release | A protected `v*` Git tag on the CAPLXC repository | Validation, two Linux binaries, two image platform scans and SBOMs, signatures, provenance, assets and generated GitHub release notes |

Go caching uses `go.sum` as an input. Buildx caches are scoped to validation, main and release builds. Pull-request jobs receive read-only repository access. The publish jobs authenticate to GHCR with the workflow's `GITHUB_TOKEN`. Essential checks use GitHub-hosted runners and open-source scanners.

## Local checks and container builds

Use Bash, GNU Make, Go from `go.mod`, Docker with Buildx, and Mike Farah's `yq` v4. Run `make lint test` and `make verify-versions`. Run `make verify` from a clean Git checkout to check that formatting, modules and generated artifacts match HEAD. The tests fetch the matching Kubernetes envtest binaries. Live Proxmox tests remain available through `make test-e2e` in a separately configured environment.

```bash
docker buildx build --platform linux/amd64 --load -t caplxc:dev .
docker run --rm caplxc:dev --help
make release-artifacts RELEASE_VERSION=v0.0.1
bash hack/validate-release.sh v0.0.1
make release-checksums
(cd out && sha256sum --check checksums.txt)
```

The release validator uses an amd64 Linux clusterctl binary, Python 3 with PyYAML and jsonschema, curl, and public upstream schemas. It validates Kubernetes resources, CAPLXC's release contract, the Operator resource, and a workload generated with clusterctl. Local asset generation writes to `out/`. The release workflow adds both image SBOMs and the immutable digest record before computing checksums.

## Version and image policy

Prepare a new release series with `bash hack/release.sh v0.2.0 v1beta2` and commit the metadata and local provider version changes through a pull request. Push an exact version tag from merged `main`. Examples are `v0.0.1` and `v0.2.0-rc.1`. The workflow accepts SemVer tags whose characters and length are supported by OCI registries.

| Image tag | Published for |
| --- | --- |
| `sha-<full commit SHA>` | Builds on `main` |
| `main` | The current default branch build |
| `vX.Y.Z` | Stable releases |
| `vX.Y.Z-rc.N` and other valid SemVer pre-release tags | Pre-releases |
| `latest` | The highest published stable version |

All tags use `ghcr.io/marxlnfcs/cluster-api-provider-proxmox-lxc`. The release workflow builds by digest, scans and signs the image index, and checks GHCR before assigning the version tag. A retry can reuse a version tag when its Cosign signature verifies against the same tagged workflow. The release asset `image-digest.txt` records the reference to use for digest pinning.

GitHub creates container packages as private by default. For anonymous pulls from management clusters, open the package's settings after the first push and change its visibility to Public. [GitHub package visibility](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility)

GitHub Releases carry `infrastructure-components.yaml`, `metadata.yaml`, the default and alternative `cluster-template*.yaml` files, Linux controller binaries, platform SPDX SBOMs, `image-digest.txt`, `checksums.txt`, `LICENSE` and `NOTICE`. The manifest uses the exact release image tag. The image includes the original CAPMOX attribution and license in `/licenses/`.

## Repository settings and remote validation

Configure these in GitHub once the target repository and package exist.

- Set `main` as the default branch. Require pull requests, code-owner reviews, and passing checks from CI, Build's container validation, and Security. Confirm exact check names in the first hosted runs.
- Create a tag ruleset for `v*` limiting creation to release maintainers and protecting release tags from updates and deletions. Enable immutable GitHub Releases if available. Limit GHCR package write access to the release and default-branch workflows and release maintainers.
- Set default workflow token access to read-only, require approval for external fork workflows as appropriate, and restrict actions to approved repositories and SHA pins. Grant the repository's Actions workflow access to the GHCR package and make the package public for public installation.
- Confirm that `@marxlnfcs` in CODEOWNERS has repository write access or replace it with the organization maintainer team. Enable Dependabot security updates, secret scanning and push protection where available, and private vulnerability reporting.
- After the first push, check a pull request build and confirm it publishes no image. Check that the `main` and commit tags resolve to the expected two-platform index. Run a protected pre-release tag and verify the assets, signature and attestations. Confirm that `latest` still points to a stable version. Verify a stable release separately and compare its asset checksums, image index, signed digest, and latest alias.
- From clean test management clusters, install, upgrade, and remove using each method in the [installation guide](installation.md). Install CAPMOX and CAPLXC together on a disposable management cluster and check both controller deployments and their resources. Live workload creation requires a Proxmox test environment.

Dependabot updates Go modules, Actions references and the Docker bases. Use the version bump scripts in `hack/` for dependencies tracked in several files, and run `make verify-versions` before merging. See [SECURITY.md](../SECURITY.md) for what blocks CI and releases.
