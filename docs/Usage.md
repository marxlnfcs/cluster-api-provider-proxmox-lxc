# Provision a Kubernetes cluster in LXC containers

Follow the [installation guide](installation.md) to install CAPLXC on your management cluster. Provision a template and the two types of credentials before rendering a workload.

## Prepare a Proxmox LXC template

Prepare an **unprivileged** Debian or Ubuntu container with systemd, cloud-init, a working container runtime and the kubeadm, kubelet and kubectl versions your bootstrap configuration expects. The Proxmox host kernel and container configuration must support your Kubernetes version, container runtime and CNI. Validate this combination in your environment before using the template for a production cluster.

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

Stop the container and convert it to an LXC template in Proxmox. Keep start-on-boot disabled. The template can omit network devices or define `net0` and an optional `net1`. CAPLXC configures those interfaces on each clone before it starts. For cross-node clones, the template storage must be accessible from both nodes. CAPLXC makes a full clone and uses the template's root filesystem and mount layout.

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

## Use Proxmox SDN DHCP

For DHCP-only workloads, omit `ipv4Config` and `ipv6Config` from their `ProxmoxCluster` or `ProxmoxClusterTemplate`. The Cluster API in-cluster IPAM add-on is optional for these workloads. Keep the cluster DNS servers configured.

Set both flags inside `spec.template.spec` of each `ProxmoxMachineTemplate` that should request DHCPv4 and stateful DHCPv6. Set the bridge to the SDN VNet where the leases are served.

```yaml
lxc:
  bootstrapSSHSecretRef: caplxc-node-ssh
  dhcp4: true
  dhcp6: true
network:
  networkDevices:
    - name: net0
      bridge: dhcp
```

CAPLXC uses DHCP for the enabled families and waits for their addresses before marking the machine ready. With either flag omitted, that family uses a configured IPAM pool or falls back to DHCPv4 or IPv6 SLAAC. For a mixed DHCP and IPAM setup, configure the other family's pool on the cluster. Omit explicit machine `ipPoolRef` entries when either DHCP flag is enabled.

Use private IPv4 and IPv6 ULA leased addresses for the containers. You can put the API VIP on a separate bridge by adding a second device named `net1` to the control-plane template, for example `{name: net1, bridge: vmbr0}`. Configure kube-vip to manage the reserved address on `eth1`. CAPLXC leaves that interface unnumbered and uses only `eth0` for machine addresses. Keep `net0` as the sole interface on worker templates.

Ensure the management cluster can reach TCP 6443 at the VIP and that the network can route replies from that address. Publish only TCP 6443 externally. Add the public endpoint's DNS name to the API server's TLS SANs and keep RKE2 registration on TCP 9345 internal.

## Remove a workload

Delete its Cluster API `Cluster` and wait for Machines and ProxmoxMachines to terminate. CAPLXC stops and deletes containers whose ownership marker matches the infrastructure Machine's UID. Legacy infrastructure objects created before LXC support carry no container identity. Remove their old guests with the provider or administrative process that created them.
