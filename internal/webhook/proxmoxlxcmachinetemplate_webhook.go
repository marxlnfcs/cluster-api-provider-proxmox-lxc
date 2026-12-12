/*
Copyright 2026 IONOS Cloud.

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
	"reflect"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/cluster-api/util/topology"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/internal/service/lxcservice"
)

// ProxmoxLxcMachineTemplate is a type that implements
// the interfaces from the admission package.
type ProxmoxLxcMachineTemplate struct{}

// SetupWebhookWithManager sets up the webhook with the
// custom interfaces.
func (p *ProxmoxLxcMachineTemplate) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.ProxmoxLxcMachineTemplate{}).
		WithDefaulter(p).
		WithValidator(p).
		Complete()
}

// +kubebuilder:webhook:verbs=create;update,path=/validate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcmachinetemplate,mutating=false,failurePolicy=fail,matchPolicy=Equivalent,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachinetemplates,versions=v1alpha1,name=validation.proxmoxlxcmachinetemplate.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1
// +kubebuilder:webhook:verbs=create;update,path=/mutate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcmachinetemplate,mutating=true,failurePolicy=fail,matchPolicy=Equivalent,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachinetemplates,versions=v1alpha1,name=default.proxmoxlxcmachinetemplate.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1

// ValidateCreate implements the creation validation function.
func (p *ProxmoxLxcMachineTemplate) ValidateCreate(_ context.Context, obj runtime.Object) (warnings admission.Warnings, err error) {
	var allErrs field.ErrorList

	machine, ok := obj.(*infrav1.ProxmoxLxcMachineTemplate)
	if !ok {
		return warnings, apierrors.NewBadRequest(fmt.Sprintf("expected a ProxmoxLxcMachine but got %T", obj))
	}

	if machine.Spec.Template.Spec.ProviderID != "" {
		allErrs = append(allErrs, field.Forbidden(field.NewPath("spec", "template", "spec", "providerID"), "cannot be set in templates"))
	}

	if err := lxcservice.ValidateSpec(&machine.Spec.Template.Spec); err != nil {
		allErrs = append(allErrs, field.Invalid(field.NewPath("spec", "template", "spec"), nil, err.Error()))
	}

	if len(allErrs) == 0 {
		return nil, nil
	}

	return nil, apierrors.NewInvalid(machine.GroupVersionKind().GroupKind(), machine.Name, allErrs)
}

// ValidateUpdate implements the update validation function.
func (p *ProxmoxLxcMachineTemplate) ValidateUpdate(ctx context.Context, old, newObj runtime.Object) (warnings admission.Warnings, err error) {
	var allErrs field.ErrorList

	oldMachineTemplate, ok := old.(*infrav1.ProxmoxLxcMachineTemplate)
	if !ok {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("expected an ProxmoxLxcMachineTemplate old object but got a %T", old))
	}

	newMachineTemplate, ok := newObj.(*infrav1.ProxmoxLxcMachineTemplate)
	if !ok {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("expected an ProxmoxLxcMachineTemplate new object but got a %T", newObj))
	}

	req, err := admission.RequestFromContext(ctx)
	if err != nil {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("expected an admission.Request inside context: %v", err))
	}

	// The Cluster API topology controller performs dry-run server-side-applies to
	// decide whether it needs to rotate per-cluster ProxmoxLxcMachineTemplates during a
	// ClusterClass-driven upgrade. Enforcing immutability on those requests denies the
	// dry-run and wedges the upgrade, so skip the check for topology dry-run requests
	// (marked with the TopologyDryRunAnnotation). Regular kubectl dry-run still enforces
	// immutability, matching CAPV/CAPA/CAPD behaviour.
	if !topology.IsDryRunRequest(req, newMachineTemplate) &&
		!reflect.DeepEqual(newMachineTemplate.Spec, oldMachineTemplate.Spec) {
		allErrs = append(allErrs, field.Forbidden(field.NewPath("spec"), "ProxmoxLxcMachineTemplate is immutable"))
	}

	if len(allErrs) == 0 {
		return nil, nil
	}

	return nil, apierrors.NewInvalid(newMachineTemplate.GroupVersionKind().GroupKind(), newMachineTemplate.Name, allErrs)
}

// ValidateDelete implements the deletion validation function.
func (p *ProxmoxLxcMachineTemplate) ValidateDelete(_ context.Context, _ runtime.Object) (warnings admission.Warnings, err error) {
	return nil, nil
}

// Default implements the defaulting (mutating) webhook for ProxmoxLxcMachineTemplates.
func (p *ProxmoxLxcMachineTemplate) Default(_ context.Context, _ runtime.Object) error {
	return nil
}
