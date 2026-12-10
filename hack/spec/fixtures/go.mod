module github.com/ethalium/cluster-api-provider-proxmox-lxc

go 1.25.0

replace (
	k8s.io/apimachinery => k8s.io/apimachinery v0.32.3
	k8s.io/utils => k8s.io/utils v0.0.0-20241104100929-3ea5e8cea738
	sigs.k8s.io/cluster-api => sigs.k8s.io/cluster-api v1.10.4
)

require (
	k8s.io/api v0.32.3
	k8s.io/apimachinery v0.32.3
	k8s.io/client-go v0.32.3
	sigs.k8s.io/cluster-api v1.10.4
	sigs.k8s.io/cluster-api/test v1.10.4
)

require (
	k8s.io/utils v0.0.0-20241104100929-3ea5e8cea738 // indirect
)
