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

package scope

import (
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/conditions"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/kubernetes/ipam"
)

// MachineScopeParams defines the input parameters used to create a new MachineScope.
type MachineScopeParams struct {
	Client            client.Client
	Logger            *logr.Logger
	Cluster           *clusterv1.Cluster
	Machine           *clusterv1.Machine
	InfraCluster      *ClusterScope
	ProxmoxLxcMachine *infrav1.ProxmoxLxcMachine
	IPAMHelper        *ipam.Helper
	// APIReader reads from the API server instead of the cache. Defaults to Client.
	APIReader client.Reader
}

// MachineScope defines a scope defined around a machine and its cluster.
type MachineScope struct {
	*logr.Logger
	apiReader   client.Reader
	patchHelper *patch.Helper

	Cluster           *clusterv1.Cluster
	Machine           *clusterv1.Machine
	InfraCluster      *ClusterScope
	ProxmoxLxcMachine *infrav1.ProxmoxLxcMachine
	IPAMHelper        *ipam.Helper
}

// NewMachineScope creates a new MachineScope from the supplied parameters.
// This is meant to be called for each reconcile iteration.
func NewMachineScope(params MachineScopeParams) (*MachineScope, error) {
	if params.Client == nil {
		return nil, errors.New("Client is required when creating a MachineScope")
	}
	if params.Machine == nil {
		return nil, errors.New("Machine is required when creating a MachineScope")
	}
	if params.Cluster == nil {
		return nil, errors.New("Cluster is required when creating a MachineScope")
	}
	if params.ProxmoxLxcMachine == nil {
		return nil, errors.New("ProxmoxLxcMachine is required when creating a MachineScope")
	}
	if params.InfraCluster == nil {
		return nil, errors.New("ProxmoxLxcCluster is required when creating a MachineScope")
	}
	if params.IPAMHelper == nil {
		return nil, errors.New("IPAMHelper is required when creating a MachineScope")
	}
	if params.Logger == nil {
		logger := log.FromContext(context.Background())
		params.Logger = &logger
	}

	if params.APIReader == nil {
		params.APIReader = params.Client
	}

	helper, err := patch.NewHelper(params.ProxmoxLxcMachine, params.Client)
	if err != nil {
		return nil, errors.Wrap(err, "failed to init patch helper")
	}
	return &MachineScope{
		Logger:      params.Logger,
		apiReader:   params.APIReader,
		patchHelper: helper,

		Cluster:           params.Cluster,
		Machine:           params.Machine,
		InfraCluster:      params.InfraCluster,
		ProxmoxLxcMachine: params.ProxmoxLxcMachine,
		IPAMHelper:        params.IPAMHelper,
	}, nil
}

// Name returns the ProxmoxLxcMachine name.
func (m *MachineScope) Name() string {
	return m.ProxmoxLxcMachine.Name
}

// Namespace returns the namespace name.
func (m *MachineScope) Namespace() string {
	return m.ProxmoxLxcMachine.Namespace
}

// IsControlPlane returns true if the machine is a control plane.
func (m *MachineScope) IsControlPlane() bool {
	return util.IsControlPlaneMachine(m.Machine)
}

// Role returns the machine role from the labels.
func (m *MachineScope) Role() string {
	if util.IsControlPlaneMachine(m.Machine) {
		return "control-plane"
	}
	return "node"
}

// GetProviderID returns the ProxmoxLxcMachine providerID from the spec.
func (m *MachineScope) GetProviderID() string {
	return m.ProxmoxLxcMachine.Spec.ProviderID
}

// SetProviderID sets the ProxmoxLxcMachine providerID in spec.
func (m *MachineScope) SetProviderID(instanceID string) {
	providerID := fmt.Sprintf("proxmox://%s", instanceID)
	m.ProxmoxLxcMachine.Spec.ProviderID = providerID
}

// SetReady sets the ProxmoxLxcMachine Ready Status.
func (m *MachineScope) SetReady() {
	m.ProxmoxLxcMachine.Status.Initialization.Provisioned = new(true)
}

// SetNotReady sets the ProxmoxLxcMachine Ready Status to false.
func (m *MachineScope) SetNotReady() {
	m.ProxmoxLxcMachine.Status.Initialization.Provisioned = new(false)
}

// SetAnnotation sets a key value annotation on the ProxmoxLxcMachine.
func (m *MachineScope) SetAnnotation(key, value string) {
	if m.ProxmoxLxcMachine.Annotations == nil {
		m.ProxmoxLxcMachine.Annotations = map[string]string{}
	}
	m.ProxmoxLxcMachine.Annotations[key] = value
}

// PatchObject persists the machine spec and status.
func (m *MachineScope) PatchObject() error {
	// always update the readyCondition.
	_ = conditions.SetSummaryCondition(m.ProxmoxLxcMachine, m.ProxmoxLxcMachine, "Ready",
		conditions.ForConditionTypes{infrav1.ProxmoxLxcMachineContainerProvisionedCondition},
	)

	// Patch the ProxmoxLxcMachine resource.
	return m.patchHelper.Patch(
		context.TODO(),
		m.ProxmoxLxcMachine,
		patch.WithOwnedConditions{Conditions: []string{
			"Ready",
			infrav1.ProxmoxLxcMachineContainerProvisionedCondition,
		}})
}

// SetAddresses sets the addresses in the status.
func (m *MachineScope) SetAddresses(addr []clusterv1.MachineAddress) {
	m.ProxmoxLxcMachine.Status.Addresses = addr
}

// Close the MachineScope by updating the machine spec, machine status.
func (m *MachineScope) Close() error {
	return m.PatchObject()
}

// GetBootstrapSecret obtains the bootstrap data secret.
func (m *MachineScope) GetBootstrapSecret(ctx context.Context, secret *corev1.Secret) error {
	if m.Machine.Spec.Bootstrap.DataSecretName == nil {
		return errors.New("Machine has no bootstrap Secret reference")
	}
	secretKey := types.NamespacedName{
		Namespace: m.ProxmoxLxcMachine.GetNamespace(),
		Name:      *m.Machine.Spec.Bootstrap.DataSecretName,
	}

	return m.apiReader.Get(ctx, secretKey, secret)
}
