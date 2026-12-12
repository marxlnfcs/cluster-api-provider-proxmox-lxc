/*
Copyright 2023-2026 IONOS Cloud.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

// Conditions and Reasons for ProxmoxLxcCluster.
//
// The Ready condition is a summary condition that is set by the controller using
// conditions.SetSummaryCondition and aggregates the following conditions:
// - ProxmoxAvailable
// - Paused (managed by CAPI).
const (
	// ProxmoxLxcClusterProxmoxAvailableCondition documents the availability of the
	// underlying Proxmox infrastructure used by the ProxmoxLxcCluster.
	ProxmoxLxcClusterProxmoxAvailableCondition = "ProxmoxAvailable"

	// ProxmoxLxcClusterProxmoxAvailableProxmoxUnreachableReason documents a controller
	// detecting issues with Proxmox reachability.
	ProxmoxLxcClusterProxmoxAvailableProxmoxUnreachableReason = "ProxmoxUnreachable"

	// ProxmoxLxcClusterProxmoxAvailableCredentialsNotFoundReason documents a controller
	// detecting that credentials are unavailable because spec.credentialsRef is
	// not set or the referenced credentials secret was not found.
	ProxmoxLxcClusterProxmoxAvailableCredentialsNotFoundReason = "CredentialsNotFound"

	// ProxmoxLxcClusterProxmoxAvailableMissingControlPlaneEndpointReason documents a
	// missing Control Plane endpoint when the cluster uses an externally managed
	// control plane.
	ProxmoxLxcClusterProxmoxAvailableMissingControlPlaneEndpointReason = "MissingControlPlaneEndpoint"

	// ProxmoxLxcClusterProxmoxAvailableDeletingReason documents a ProxmoxLxcCluster being deleted.
	ProxmoxLxcClusterProxmoxAvailableDeletingReason = "Deleting"
)

// Conditions and Reasons for ProxmoxLxcMachine.
//
// The Ready condition is a summary condition that is set by the controller using
// conditions.SetSummaryCondition and aggregates the following conditions:
// - VirtualMachineProvisioned
// - Paused (managed by CAPI).
const (
	// ProxmoxLxcMachineVirtualMachineProvisionedCondition documents the status of the
	// provisioning of a ProxmoxLxcMachine and its underlying virtual machine.
	ProxmoxLxcMachineVirtualMachineProvisionedCondition = "VirtualMachineProvisioned"

	// ProxmoxLxcMachineVirtualMachineProvisionedCloningReason documents a ProxmoxLxcMachine
	// currently executing the clone operation.
	ProxmoxLxcMachineVirtualMachineProvisionedCloningReason = "Cloning"

	// ProxmoxLxcMachineVirtualMachineProvisionedCloningFailedReason documents a ProxmoxLxcMachine
	// controller detecting an error while cloning; these errors are usually transient
	// and the controller automatically retries.
	ProxmoxLxcMachineVirtualMachineProvisionedCloningFailedReason = "CloningFailed"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForDiskReconciliationReason documents
	// a ProxmoxLxcMachine waiting for the disks to be resized.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForDiskReconciliationReason = "WaitingForDiskReconciliation"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForStaticIPAllocationReason documents
	// a ProxmoxLxcMachine waiting for the allocation of a static IP address.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForStaticIPAllocationReason = "WaitingForStaticIPAllocation"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForBootstrapDataReconciliationReason
	// documents a ProxmoxLxcMachine waiting for the reconciliation of bootstrap data
	// for cloud-init/ignition.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForBootstrapDataReconciliationReason = "WaitingForBootstrapDataReconciliation"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForVMPowerUpReason documents a
	// ProxmoxLxcMachine waiting for Proxmox to power it on.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForVMPowerUpReason = "WaitingForVMPowerUp"

	// ProxmoxLxcMachineVirtualMachineProvisionedPoweringOnFailedReason documents a
	// ProxmoxLxcMachine controller detecting an error while powering on; these errors
	// are usually transient and the controller automatically retries.
	ProxmoxLxcMachineVirtualMachineProvisionedPoweringOnFailedReason = "PoweringOnFailed"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForCloudInitReason documents a
	// ProxmoxLxcMachine waiting for cloud-init to complete.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForCloudInitReason = "WaitingForCloudInit"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForBootstrapReadyReason documents
	// a ProxmoxLxcMachine waiting for the bootstrap process to complete.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForBootstrapReadyReason = "WaitingForBootstrapReady"

	// ProxmoxLxcMachineVirtualMachineProvisionedWaitingForClusterAPIMachineAddressesReason
	// documents a ProxmoxLxcMachine assigning host addresses for Cluster API.
	ProxmoxLxcMachineVirtualMachineProvisionedWaitingForClusterAPIMachineAddressesReason = "WaitingForClusterAPIMachineAddresses"

	// ProxmoxLxcMachineVirtualMachineProvisionedVMProvisionFailedReason documents a failure
	// during virtual machine provisioning.
	ProxmoxLxcMachineVirtualMachineProvisionedVMProvisionFailedReason = "VMProvisionFailed"

	// ProxmoxLxcMachineVirtualMachineProvisionedTaskFailedReason documents a Proxmox task
	// failure; the controller will automatically retry, but user intervention might
	// be required.
	ProxmoxLxcMachineVirtualMachineProvisionedTaskFailedReason = "TaskFailed"

	// ProxmoxLxcMachineVirtualMachineProvisionedDeletingReason documents a ProxmoxLxcMachine
	// being deleted.
	ProxmoxLxcMachineVirtualMachineProvisionedDeletingReason = "Deleting"

	// ProxmoxLxcMachineVirtualMachineProvisionedDeletionFailedReason documents a failure
	// during virtual machine deletion.
	ProxmoxLxcMachineVirtualMachineProvisionedDeletionFailedReason = "DeletionFailed"
)

// ProxmoxLxcMachineContainerProvisionedCondition reports LXC infrastructure readiness.
const ProxmoxLxcMachineContainerProvisionedCondition = "ContainerProvisioned"
