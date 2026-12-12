# Provision a Kubernetes cluster in LXC containers

Follow the [installation guide](installation.md) to install CAPLXC on your management cluster. Prepare an LXC source and the two types of credentials before rendering a workload.

## Prepare a Proxmox LXC source

Prepare a Debian or Ubuntu container with systemd, cloud-init, a working container runtime and the tools your bootstrap configuration expects. The Proxmox host kernel and container configuration must support your Kubernetes version, container runtime and CNI. Validate this combination in your environment before using the source for a production cluster.

Configure the guest to use NoCloud and keep Proxmox in charge of interface setup. Run the following in the template guest before converting it to a template.

```sh
cat >/etc/cloud/cloud.cfg.d/99-caplxc.cfg <<'EOF'
datasource_list: [NoCloud]
network:
  config: disabled
EOF
cloud-init clean --logs --seed --machine-id
touch /etc/cloud/cloud-init.disabled
```

Stop the prepared container and use its ID as `templateID`, or convert it to an LXC template in Proxmox. Keep start-on-boot disabled. The source can omit network devices or define `net0` and an optional `net1`. CAPLXC configures those interfaces on each clone before it starts. For cross-node clones, the source storage must be accessible from both nodes. CAPLXC makes a full clone and uses the source's root filesystem and mount layout.

CAPLXC accepts unprivileged sources by default. To use a prepared privileged source, set `spec.template.spec.lxc.allowPrivileged: true` on each `ProxmoxLxcMachineTemplate` that references it. Keep the existing bootstrap SSH Secret reference in the same `lxc` block. The clone inherits its privilege mode from the source. A privileged LXC shares the Proxmox host kernel and has weaker isolation, so use trusted images and bootstrap data for these machines.

```yaml
spec:
  template:
    spec:
      templateID: 900
      lxc:
        bootstrapSSHSecretRef: caplxc-node-ssh
        allowPrivileged: true
```

## Set up bootstrap credentials

Configure the Proxmox API token as described in the [installation guide](installation.md). Its permissions must allow reading the selected nodes, templates, guests and tasks, allocating the new container, updating its configuration, and starting, rebooting, stopping and removing it. Include the relevant storage, pool and bridge permissions for your deployment. [Proxmox container API](https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/lxc)

Create a separate SSH identity for bootstrap. Its host-side account must be able to run `pct exec` on the eligible Proxmox nodes. Treat it as a privileged Proxmox credential. Restrict its use to CAPLXC and grant access to the workload namespace Secret to trusted administrators only. Populate `known_hosts` with independently verified host keys.

```bash
kubectl -n default create secret generic caplxc-node-ssh \
  --from-file=ssh-privatekey=/secure/path/caplxc-key \
  --from-file=known_hosts=/secure/path/proxmox-known-hosts
```

The Secret can also contain `username` (default `root`) and `node-addresses`, a JSON object mapping Proxmox node names to SSH addresses such as `{"pve1":"pve1.example.net:22"}`. Without a mapping the controller connects to each Proxmox node name on port 22. The selected endpoint must match a name and port in `known_hosts`. Create the Secret in the workload namespace and set `CAPLXC_BOOTSTRAP_SSH_SECRET` if you use a different Secret name.

The controller starts the clone with cloud-init disabled, streams the NoCloud seed over SSH inside the container with `pct exec`, enables cloud-init and reboots the container. It marks the infrastructure ready after cloud-init succeeds and the container reports a reachable-scope address. The seed contains the workload's bootstrap Secret data and is written with root-only file permissions.

## Render and apply the workload

Export variables for your environment. The values in this example use a documentation subnet.

```bash
export PROXMOX_SOURCENODE=pve1 LXC_TEMPLATE_ID=9000 BRIDGE=vmbr0
export CONTROL_PLANE_ENDPOINT_IP=192.0.2.10
export NODE_IP_RANGES='["192.0.2.11-192.0.2.26"]' IP_PREFIX=24
export GATEWAY=192.0.2.1 DNS_SERVERS='["192.0.2.53"]'
export SSH_AUTHORIZED_KEYS='"ssh-ed25519 YOUR_PUBLIC_KEY"'
clusterctl --config examples/clusterctl.yaml generate cluster example \
  --infrastructure proxmox-lxc:v0.0.1 --kubernetes-version v1.34.11 \
  --control-plane-machine-count 1 --worker-machine-count 1 > cluster.yaml
kubectl apply -f cluster.yaml
```

Reserve `CONTROL_PLANE_ENDPOINT_IP` outside the node address pool. The example uses kube-vip on `eth0` for its control-plane endpoint. Install a compatible CNI after the control-plane API is reachable. The [example bootstrap configuration](../templates/cluster-template.yaml) sets kubelet's `provider-id` from the NoCloud instance ID. Keep that setting when using custom kubeadm bootstrap templates.

## Select node addressing

Set the mode for each address family in the `ProxmoxLxcCluster` spec, or in the `ProxmoxLxcClusterTemplate`'s `spec.template.spec`. Point each machine's `net0` bridge at the SDN VNet where the leases or router advertisements are served. Keep the cluster DNS servers configured.

```yaml
ipv4Config:
  mode: dhcp
ipv6Config:
  mode: slaac
```

- `dhcp` requests a DHCPv4 or stateful DHCPv6 address. CAPLXC waits for an address in each enabled DHCP family during provisioning.
- `slaac` uses IPv6 router advertisements and is available for IPv6 only.
- `ipam` uses the Cluster API in-cluster IPAM provider. Supply `addresses`, `prefix`, and `gateway`. Existing pools with no `mode` continue to work.

When using DHCP or SLAAC, omit the pool fields for that address family. For mixed setups, configure the other family's pool on the cluster and omit per-machine `ipPoolRef` entries. A machine's selected zone can set its own per-family configuration. Cluster DHCP and SLAAC modes apply to families without a zone override. Addressing changes take effect when CAPLXC configures new containers.

Earlier builds of `v0.0.1` used `lxc.dhcp4` and `lxc.dhcp6` on the machine template. The latest `v0.0.1` controller and CRDs support those existing manifests and the new cluster modes. If you already installed the earlier build, refresh the provider manifests and controller image before applying `mode` fields.

Use private IPv4 and IPv6 ULA leased addresses for the containers. You can put the API VIP on a separate bridge by adding a second device named `net1` to the control-plane template, for example `{name: net1, bridge: vmbr0}`. Configure kube-vip to manage the reserved address on `eth1`. CAPLXC leaves that interface unnumbered and uses only `eth0` for machine addresses. Keep `net0` as the sole interface on worker templates.

Ensure the management cluster can reach TCP 6443 at the VIP and that the network can route replies from that address. Publish only TCP 6443 externally. Add the public endpoint's DNS name to the API server's TLS SANs and keep RKE2 registration on TCP 9345 internal.

## Remove a workload

Delete its Cluster API `Cluster` and wait for Machines and ProxmoxLxcMachines to terminate. CAPLXC stops and deletes containers whose ownership marker matches the infrastructure Machine's UID. Legacy infrastructure objects created before LXC support carry no container identity. Remove their old guests with the provider or administrative process that created them.
