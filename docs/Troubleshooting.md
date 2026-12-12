# Troubleshoot LXC provisioning

Check the infrastructure machine and controller first.

```bash
kubectl describe proxmoxlxcmachine -n default MACHINE_NAME
kubectl -n caplxc-system logs deployment/caplxc-controller-manager
```

- **Clone fails.** Check the source ID (`templateID`) and node. The source must be a template or a stopped LXC. A privileged source requires `lxc.allowPrivileged: true` in the machine spec. Inspect the Proxmox task referenced by the machine's status and confirm the API token can access the source and destination storage.
- **Network waits.** Check the IPAM claim and confirm Proxmox sees a global-scope address on the guest's `eth0`. For static configuration, each pool must supply a valid address, prefix and gateway of the same family.
- **SSH fails.** Check the Secret in the workload namespace, the resolved node address and port, the verified host key, and the account's permission to run `pct exec`.
- **Cloud-init fails or stays pending.** Confirm the template was cleaned and disabled before conversion, uses NoCloud, and leaves network configuration to Proxmox. Check `cloud-init status --long` and the cloud-init service logs inside the container.
- **Delete waits.** Check whether the Proxmox configuration is locked or a stop or delete task is still running. CAPLXC waits for the task and checks the guest ID before releasing its finalizer.
