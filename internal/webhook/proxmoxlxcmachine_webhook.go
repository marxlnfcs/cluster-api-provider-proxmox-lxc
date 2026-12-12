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

// Package webhook contains webhooks for the custom resources.
package webhook

import (
	"context"
	"fmt"

	"github.com/google/go-cmp/cmp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/internal/service/lxcservice"
)

// ProxmoxLxcMachine validates the LXC machine configuration.
type ProxmoxLxcMachine struct{}

// SetupWebhookWithManager registers the machine webhooks.
func (p *ProxmoxLxcMachine) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).For(&infrav1.ProxmoxLxcMachine{}).WithDefaulter(p).WithValidator(p).Complete()
}

//+kubebuilder:webhook:verbs=create;update,path=/validate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcmachine,mutating=false,failurePolicy=fail,matchPolicy=Equivalent,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachines,versions=v1alpha1,name=validation.proxmoxlxcmachine.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1
//+kubebuilder:webhook:verbs=create;update,path=/mutate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcmachine,mutating=true,failurePolicy=fail,matchPolicy=Equivalent,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachines,versions=v1alpha1,name=default.proxmoxlxcmachine.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1

func (*ProxmoxLxcMachine) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	machine, ok := obj.(*infrav1.ProxmoxLxcMachine)
	if !ok {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("expected a ProxmoxLxcMachine but got %T", obj))
	}
	if err := lxcservice.ValidateSpec(&machine.Spec); err != nil {
		return nil, apierrors.NewBadRequest(err.Error())
	}
	return nil, nil
}

func (*ProxmoxLxcMachine) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	oldMachine, okOld := oldObj.(*infrav1.ProxmoxLxcMachine)
	newMachine, okNew := newObj.(*infrav1.ProxmoxLxcMachine)
	if !okOld || !okNew {
		return nil, apierrors.NewBadRequest("expected two ProxmoxLxcMachine objects")
	}
	if oldMachine.Spec.LXC == nil && newMachine.Spec.LXC == nil {
		// Existing objects can still be updated or removed safely.
		return nil, nil
	}
	before, after := oldMachine.Spec, newMachine.Spec
	// The controller sets providerID once the container has bootstrapped.
	before.ProviderID, after.ProviderID = "", ""
	if !cmp.Equal(before, after) {
		return nil, apierrors.NewBadRequest("container provisioning settings are immutable; create a replacement machine to change them")
	}
	return nil, nil
}

func (*ProxmoxLxcMachine) ValidateDelete(context.Context, runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func (*ProxmoxLxcMachine) Default(context.Context, runtime.Object) error {
	return nil
}
