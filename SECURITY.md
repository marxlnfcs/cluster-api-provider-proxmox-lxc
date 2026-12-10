# Security policy

Report vulnerabilities privately through [GitHub private vulnerability reporting](https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/security/advisories/new). Include affected versions and enough information to reproduce and assess the issue. Remove credentials and customer data from the report.

## Automated checks

- `govulncheck` fails the Security workflow and blocks releases when it finds a reachable known vulnerability or cannot complete its analysis.
- Gitleaks scans the pull request range or the Git history for other runs. A detected secret or failed scan blocks the workflow.
- Trivy blocks container validation and releases for fixable high or critical vulnerabilities and scan errors. Releases scan both architecture images. Track other findings through dependency maintenance.
- Release images carry BuildKit provenance and SBOM attestations, and Cosign signs the index by digest. GitHub artifact attestations cover the image and release assets in public repositories. Release checksums and SPDX SBOMs accompany the assets.
- Dependabot checks for Go, Docker and GitHub Actions updates. Review security updates with the same checks as other changes.

To verify a release locally, download its assets and run `sha256sum --check checksums.txt`. Use the digest in `image-digest.txt` for verification against the tagged workflow.

```bash
VERSION=v0.0.1
cosign verify \
  --certificate-identity "https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/.github/workflows/release.yaml@refs/tags/$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  "$(cat image-digest.txt)"
```
