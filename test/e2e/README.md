# Live LXC tests

Use a disposable Proxmox test environment with [an unprivileged LXC template](../../docs/Usage.md). E2E tests create and delete real containers. Point the API and SSH credentials at the test environment.

Set `PROXMOX_URL`, `PROXMOX_TOKEN`, `PROXMOX_SECRET`, `PROXMOX_SOURCENODE` and `LXC_TEMPLATE_ID`. Configure the bridge, IP ranges and control-plane endpoint in your environment or E2E config. Set `CAPLXC_E2E_SSH_KEY_FILE` and `CAPLXC_E2E_KNOWN_HOSTS_FILE` to the bootstrap SSH files. Optionally set `CAPLXC_E2E_SSH_USERNAME` and `CAPLXC_E2E_NODE_ADDRESSES` for node overrides.

```bash
make test-e2e
```

The suite creates the SSH Secret and a CNI ClusterResourceSet in each test namespace and uses the release's LXC cluster template.
