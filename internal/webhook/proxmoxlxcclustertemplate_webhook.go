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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
)

var _ admission.CustomValidator = &ProxmoxLxcClusterTemplate{}

// ProxmoxLxcClusterTemplate is a type that implements
// the interfaces from the admission package.
type ProxmoxLxcClusterTemplate struct{}

// SetupWebhookWithManager sets up the webhook with the
// custom interfaces.
func (p *ProxmoxLxcClusterTemplate) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.ProxmoxLxcClusterTemplate{}).
		WithValidator(p).
		WithDefaulter(p).
		Complete()
}

// +kubebuilder:webhook:verbs=create;update,path=/validate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcclustertemplate,mutating=false,failurePolicy=fail,matchPolicy=Exact,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcclustertemplates,versions=v1alpha1,name=validation.proxmoxlxcclustertemplate.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1
// +kubebuilder:webhook:verbs=create;update,path=/mutate-infrastructure-cluster-x-k8s-io-v1alpha1-proxmoxlxcclustertemplate,mutating=true,failurePolicy=fail,matchPolicy=Exact,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcclustertemplates,versions=v1alpha1,name=default.proxmoxlxcclustertemplate.infrastructure.cluster.x-k8s.io,admissionReviewVersions=v1

// Default implements the defaulting (mutating) webhook for ProxmoxLxcCluster.
func (p *ProxmoxLxcClusterTemplate) Default(_ context.Context, _ runtime.Object) error {
	return nil
}

// ValidateCreate implements the creation validation function.
func (*ProxmoxLxcClusterTemplate) ValidateCreate(_ context.Context, obj runtime.Object) (warnings admission.Warnings, err error) {
	cluster, ok := obj.(*infrav1.ProxmoxLxcClusterTemplate)
	if !ok {
		return warnings, apierrors.NewBadRequest(fmt.Sprintf("expected a ProxmoxLxcClusterTemplate but got %T", obj))
	}

	if err := validateControlPlaneEndpoint(&cluster.Spec.Template.Spec, cluster.GroupVersionKind().GroupKind(), cluster.GetName()); err != nil {
		warnings = append(warnings, fmt.Sprintf("cannot create proxmox cluster template %s", cluster.GetName()))
		return warnings, err
	}

	return warnings, nil
}

// ValidateDelete implements the deletion validation function.
func (*ProxmoxLxcClusterTemplate) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

// ValidateUpdate implements the update validation function.
func (*ProxmoxLxcClusterTemplate) ValidateUpdate(_ context.Context, _ runtime.Object, newObj runtime.Object) (warnings admission.Warnings, err error) {
	newCluster, ok := newObj.(*infrav1.ProxmoxLxcClusterTemplate)
	if !ok {
		return warnings, apierrors.NewBadRequest(fmt.Sprintf("expected a ProxmoxLxcClusterTemplate but got %T", newCluster))
	}

	if err := validateControlPlaneEndpoint(&newCluster.Spec.Template.Spec, newCluster.GroupVersionKind().GroupKind(), newCluster.GetName()); err != nil {
		warnings = append(warnings, fmt.Sprintf("cannot update proxmox cluster %s", newCluster.GetName()))
		return warnings, err
	}

	return warnings, nil
}
