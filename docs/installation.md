# Install CAPLXC

Use a Kubernetes management cluster supported by Cluster API v1.12, an installed cert-manager, and credentials for the Proxmox API. The `in-cluster` IPAM provider is required for templates that allocate node addresses through it. Choose one installation method per management cluster.

The examples use CAPLXC `v0.0.1`. They require access to the release assets and controller image. Prepare an [unprivileged LXC template and a bootstrap SSH Secret](Usage.md) before generating workloads.

## Install with clusterctl

Install the `v1.12.11` clusterctl binary and use [examples/clusterctl.yaml](../examples/clusterctl.yaml) as your configuration. It registers `proxmox-lxc` with the components URL format expected by Cluster API. Download the corresponding release asset at this URL.

```text
https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/releases/download/v0.0.1/infrastructure-components.yaml
```

clusterctl reads `metadata.yaml` and `cluster-template.yaml` from the same GitHub Release. It uses metadata to match the release series to the `v1beta2` contract.

Supply `PROXMOX_URL`, `PROXMOX_TOKEN` and `PROXMOX_SECRET` from your local secret manager before initialization. This example initializes the management cluster with core, kubeadm bootstrap and control-plane, in-cluster IPAM and CAPLXC.

```bash
clusterctl --config examples/clusterctl.yaml init \
  --core cluster-api:v1.12.11 \
  --bootstrap kubeadm:v1.12.11 --control-plane kubeadm:v1.12.11 \
  --ipam in-cluster:v1.1.0 \
  --infrastructure proxmox-lxc:v0.0.1
kubectl -n caplxc-system rollout status deployment/caplxc-controller-manager
```

Use the workload variables in [Usage](Usage.md) to render a cluster.

```bash
clusterctl --config examples/clusterctl.yaml generate cluster example \
  --infrastructure proxmox-lxc:v0.0.1 --kubernetes-version v1.34.11 \
  --control-plane-machine-count 1 --worker-machine-count 1 > cluster.yaml
```

Before upgrading, check the release notes and run `clusterctl --config examples/clusterctl.yaml upgrade plan`. Apply the chosen version with `clusterctl --config examples/clusterctl.yaml upgrade apply --infrastructure proxmox-lxc:VERSION`. Upgrade the other providers according to the plan if the Cluster API contract changes.

To remove CAPLXC, first delete its workload Clusters and wait for infrastructure cleanup. Then run `clusterctl --config examples/clusterctl.yaml delete --infrastructure proxmox-lxc`. Add `--include-crd --include-namespace` only after confirming the namespace and CAPLXC custom resources can be removed.

## Install with Cluster API Operator

Use [Cluster API Operator v0.30.1](https://github.com/kubernetes-sigs/cluster-api-operator/releases/tag/v0.30.1) with its `operator.cluster.x-k8s.io/v1alpha2` API and a `v1beta2` core provider. Keep core, bootstrap, control-plane and IPAM provider installation under the same management workflow.

Create the settings Secret first. Use a private local `envfile` containing the uppercase variable names `PROXMOX_URL`, `PROXMOX_TOKEN` and `PROXMOX_SECRET` as `KEY=value` lines.

```bash
kubectl create namespace caplxc-system
kubectl -n caplxc-system create secret generic caplxc-proxmox-settings --from-env-file=envfile
kubectl apply -f examples/operator-infrastructure-provider.yaml
kubectl -n caplxc-system wait --for=condition=Ready infrastructureprovider/proxmox-lxc --timeout=5m
```

The [Operator example](../examples/operator-infrastructure-provider.yaml) sets `spec.fetchConfig.url` to `https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc/releases/v0.0.1/infrastructure-components.yaml` and `spec.version` to the matching tag. The Operator constructs the GitHub download URL and fetches the components and metadata.

### Install the Operator and providers with Helm

With cert-manager running, use [operator-helm-values.yaml](../examples/operator-helm-values.yaml) in the Operator chart. The values create the `proxmox-lxc` provider in `caplxc-system` and install the Cluster API core, RKE2 bootstrap and control plane, and in-cluster IPAM providers in `capi-system`. The RKE2 provider pin uses the Cluster API v1.12 release line.

Create the two namespaces if they do not exist. Create the CAPLXC settings Secret in `caplxc-system` using the command above and your private `envfile`. Then run the chart with the values file.

```bash
helm repo add capi-operator https://kubernetes-sigs.github.io/cluster-api-operator
helm repo update capi-operator
helm upgrade --install capi-operator capi-operator/cluster-api-operator \
  --namespace capi-operator-system --create-namespace --version 0.30.1 \
  --values examples/operator-helm-values.yaml --wait --timeout 5m
kubectl -n caplxc-system wait --for=condition=Ready infrastructureprovider/proxmox-lxc --timeout=5m
```

The Helm values already create the `InfrastructureProvider` object. For RKE2 workloads, use RKE2 control-plane and bootstrap resources with CAPLXC `v1alpha1` infrastructure references. CAPLXC requires cloud-config bootstrap, and the node's kubelet provider ID must match the CAPLXC provider ID from NoCloud metadata. The repository's workload template uses kubeadm.

For an upgrade, update the tag in `spec.version` and `spec.fetchConfig.url`, reapply the file, and check readiness. When using Helm, update the corresponding entries in the values file. To rotate credentials, create a new Secret and update `spec.configSecret.name`. For removal, first reconcile and delete CAPLXC-managed workloads. Delete the `InfrastructureProvider` resource, wait for the Operator to finish, then remove the settings Secret and the namespace if unused.

## Coexistence with CAPMOX

CAPLXC uses its own `ProxmoxLxc…` kinds in the standard `infrastructure.cluster.x-k8s.io` API group. It has a separate webhook service and configuration, controller namespace, RBAC and leader-election identity. Point workload infrastructure references to the kinds served by their provider. Use distinct workload names, guest identifiers and IP allocations when both installations share Proxmox infrastructure.

## Earlier builds of v0.0.1

Earlier builds served `ProxmoxCluster`, `ProxmoxMachine`, and their templates under `infrastructure.caplxc.cluster.x-k8s.io`. To switch a test cluster to the new API, delete the old workload with the earlier controller running and wait for its Machines and containers to be removed. Refresh the provider CRDs and controller image, then recreate the workload with manifests that use the `ProxmoxLxc…` kinds. If the Operator still has the previous `v0.0.1` cached, refresh its provider manifests and update any pinned image digest.
