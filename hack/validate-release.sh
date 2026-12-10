#!/usr/bin/env bash
# Check the rendered provider, upstream schemas, and template substitution.
set -euo pipefail

version=$1
release_dir=${2:-out}
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

capi_version=$(go list -m -f '{{.Version}}' sigs.k8s.io/cluster-api)
kubernetes_version=$(go list -m -f '{{.Version}}' k8s.io/api | sed 's/^v0\./1./')
github='https://github.com'
curl -fsSL --retry 3 "$github/kubernetes-sigs/cluster-api/releases/download/$capi_version/clusterctl-linux-amd64" -o "$scratch/clusterctl"
curl -fsSL --retry 3 "$github/cert-manager/cert-manager/releases/download/v1.19.2/cert-manager.crds.yaml" -o "$scratch/cert-manager.yaml"
curl -fsSL --retry 3 "https://raw.githubusercontent.com/kubernetes/kubernetes/v$kubernetes_version/api/openapi-spec/v3/apis__apiextensions.k8s.io__v1_openapi.json" -o "$scratch/kubernetes-crd.json"
curl -fsSL --retry 3 \
    'https://raw.githubusercontent.com/kubernetes-sigs/cluster-api-operator/2b43298ff181f7f9df57aeb7f466f6a02988c517/config/crd/bases/operator.cluster.x-k8s.io_infrastructureproviders.yaml' \
    -o "$scratch/operator.yaml"
chmod +x "$scratch/clusterctl"

go run github.com/yannh/kubeconform/cmd/kubeconform@v0.7.0 -strict -summary \
    -kubernetes-version "$kubernetes_version" -skip CustomResourceDefinition,Certificate,Issuer \
    "$release_dir/infrastructure-components.yaml"

CONTROL_PLANE_ENDPOINT_IP=192.0.2.10 NODE_IP_RANGES='["192.0.2.11-192.0.2.19"]' \
    IP_PREFIX=24 GATEWAY=192.0.2.1 DNS_SERVERS='["192.0.2.53"]' \
    BRIDGE=vmbr0 PROXMOX_SOURCENODE=pve LXC_TEMPLATE_ID=9000 \
    SSH_AUTHORIZED_KEYS='"ssh-ed25519 example release-check"' \
    "$scratch/clusterctl" --config examples/clusterctl.yaml generate cluster release-check \
    --from "$release_dir/cluster-template.yaml" --target-namespace default \
    --kubernetes-version "v$kubernetes_version" --control-plane-machine-count 1 \
    --worker-machine-count 1 --write-to "$scratch/cluster.yaml"

"/usr/bin/python3" -B hack/validate-release.py "$version" "$release_dir" \
    "$scratch/operator.yaml" "$scratch/cert-manager.yaml" "$scratch/kubernetes-crd.json" "$scratch/cluster.yaml"
