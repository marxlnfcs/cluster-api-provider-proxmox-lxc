package goproxmox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/go-logr/logr"
	pve "github.com/luthermonson/go-proxmox"
	"github.com/stretchr/testify/require"
)

func TestCloneUsesLXCAPI(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api2/json/version":
			_, _ = w.Write([]byte(`{"data":{"version":"9.1","release":"9.1"}}`))
		case "GET /api2/json/nodes/pve/status":
			_, _ = w.Write([]byte(`{"data":{}}`))
		case "GET /api2/json/nodes/pve/lxc/9000/status/current":
			_, _ = w.Write([]byte(`{"data":{"vmid":9000,"status":"stopped"}}`))
		case "GET /api2/json/nodes/pve/lxc/9000/config":
			_, _ = w.Write([]byte(`{"data":{"template":1,"unprivileged":1,"net1":"name=eth1,bridge=vmbr0,ip=manual,ip6=manual,type=veth"}}`))
		case "GET /api2/json/nodes/pve/lxc/300/interfaces":
			_, _ = w.Write([]byte(`{"data":[{"name":"eth0","inet":"192.0.2.9/24","ip-addresses":[{"ip-address":"192.0.2.8"},{"ip-address":"192.0.2.9"}]},{"name":"eth1","inet":"198.51.100.10/24"}]}`))
		case "POST /api2/json/nodes/pve/lxc/9000/clone":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode clone request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body["newid"] != float64(300) || body["description"] != "caplxc:test-uid" || body["full"] != float64(1) {
				t.Errorf("unexpected clone arguments: %+v", body)
			}
			_, _ = w.Write([]byte(`{"data":"UPID:pve:00000001:00000001:00000001:vzclone:9000:caplxc@pve:"}`))
		default:
			t.Errorf("unexpected Proxmox request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	api, err := NewAPIClient(t.Context(), logr.Discard(), server.URL)
	require.NoError(t, err)
	task, err := api.CloneContainer(t.Context(), "pve", 9000, pve.ContainerCloneOptions{
		NewID: 300, Full: true, Hostname: "new-guest", Description: "caplxc:test-uid",
	})
	require.NoError(t, err)
	require.NotEmpty(t, task.UPID)
	addresses, err := api.ContainerAddresses(t.Context(), &pve.Container{Node: "pve", VMID: 300})
	require.NoError(t, err)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("192.0.2.8"), netip.MustParseAddr("192.0.2.9")}, addresses)
}
