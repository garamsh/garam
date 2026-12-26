package v1alpha1

import "k8s.io/apimachinery/pkg/api/resource"

// ResourceRequests are the resources asked for one workspace, each more than zero. One left out is
// the place's own default (RES-1). Added in release 0.18.0.
//
// +kubebuilder:validation:XValidation:rule="!has(self.cpu) || (type(self.cpu) == int ? self.cpu > 0 : quantity(self.cpu).isGreaterThan(quantity('0')))",message="cpu is more than zero"
// +kubebuilder:validation:XValidation:rule="!has(self.memory) || (type(self.memory) == int ? self.memory > 0 : quantity(self.memory).isGreaterThan(quantity('0')))",message="memory is more than zero"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || (type(self.disk) == int ? self.disk > 0 : quantity(self.disk).isGreaterThan(quantity('0')))",message="disk is more than zero"
type ResourceRequests struct {
	// +optional
	CPU *resource.Quantity `json:"cpu,omitempty"`
	// +optional
	Memory *resource.Quantity `json:"memory,omitempty"`
	// +optional
	Disk *resource.Quantity `json:"disk,omitempty"`
}
