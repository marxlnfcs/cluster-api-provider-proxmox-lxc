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

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// ProxmoxLxcMachineTemplateSpec defines the desired state of ProxmoxLxcMachineTemplate.
type ProxmoxLxcMachineTemplateSpec struct {
	// template is the Proxmox machine template resource.
	// +required
	Template ProxmoxLxcMachineTemplateResource `json:"template,omitzero"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=proxmoxlxcmachinetemplates,scope=Namespaced,categories=cluster-api,shortName=plxcmt
// +kubebuilder:storageversion

// ProxmoxLxcMachineTemplate is the Schema for the proxmoxlxcmachinetemplates API.
type ProxmoxLxcMachineTemplate struct {
	metav1.TypeMeta `json:",inline"`
	// metadata is the standard object metadata.
	// More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// spec is the machine template spec.
	// +required
	Spec ProxmoxLxcMachineTemplateSpec `json:"spec,omitzero"`
}

// ProxmoxLxcMachineTemplateResource defines the spec and metadata for ProxmoxLxcMachineTemplate supported by capi.
type ProxmoxLxcMachineTemplateResource struct {
	// metadata is the standard object metadata.
	// More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#metadata
	// +optional
	ObjectMeta clusterv1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec is the Proxmox machine spec.
	// +required
	Spec ProxmoxLxcMachineSpec `json:"spec,omitzero"`
}

// +kubebuilder:object:root=true

// ProxmoxLxcMachineTemplateList contains a list of ProxmoxLxcMachineTemplate.
type ProxmoxLxcMachineTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ProxmoxLxcMachineTemplate `json:"items"`
}

func init() {
	objectTypes = append(objectTypes, &ProxmoxLxcMachineTemplate{}, &ProxmoxLxcMachineTemplateList{})
}
