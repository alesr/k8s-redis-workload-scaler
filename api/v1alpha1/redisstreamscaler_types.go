/*
Copyright 2026.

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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// RedisStreamScalerSpec defines the desired state of RedisStreamScaler.
// +kubebuilder:validation:XValidation:rule="self.minReplicas <= self.maxReplicas",message="minReplicas must be <= maxReplicas"
// +kubebuilder:validation:XValidation:rule="(has(self.redisAddr) && size(self.redisAddr) > 0) || has(self.redisAddressSecret)",message="redisAddr or redisAddressSecret is required"
type RedisStreamScalerSpec struct {
	// ScaleTargetRef names the target Deployment to autoscale in the same namespace as this resource.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	ScaleTargetRef string `json:"scaleTargetRef"`

	// RedisAddr is the Redis address (host:port) when redisAddressSecret is not set.
	// +optional
	RedisAddr string `json:"redisAddr,omitempty"`

	// RedisAddressSecret references a Secret key containing the Redis address (host:port).
	// +optional
	RedisAddressSecret *corev1.SecretKeySelector `json:"redisAddressSecret,omitempty"`

	// RedisPasswordSecret references an optional Secret key used for Redis AUTH.
	// +optional
	RedisPasswordSecret *corev1.SecretKeySelector `json:"redisPasswordSecret,omitempty"`

	// StreamName is the Redis stream to monitor.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	StreamName string `json:"streamName"`

	// GroupName is the consumer group used for backlog metrics.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	GroupName string `json:"groupName"`

	// MinReplicas is the lower bound for replica count.
	// +kubebuilder:validation:Minimum=0
	MinReplicas int32 `json:"minReplicas"`

	// MaxReplicas is the upper bound for replica count.
	// +kubebuilder:validation:Minimum=1
	MaxReplicas int32 `json:"maxReplicas"`

	// TasksPerPod is the target backlog capacity per pod (ceil(backlog/tasksPerPod)).
	// +kubebuilder:validation:Minimum=1
	TasksPerPod int32 `json:"tasksPerPod"`

	// CooldownPeriod is how long to wait after a scale-up before scale-down is allowed.
	// This gives worker pods time to drain in-flight work (use with terminationGracePeriodSeconds on the worker Deployment).
	// +kubebuilder:default="30s"
	// +optional
	CooldownPeriod *metav1.Duration `json:"cooldownPeriod,omitempty"`

	// PollInterval is how often the controller re-evaluates metrics when no other watch triggers fire.
	// +kubebuilder:default="10s"
	// +optional
	PollInterval *metav1.Duration `json:"pollInterval,omitempty"`
}

// RedisStreamScalerStatus defines the observed state of RedisStreamScaler.
type RedisStreamScalerStatus struct {
	// CurrentReplicas reflects the last observed replica count on the target Deployment.
	CurrentReplicas int32 `json:"currentReplicas,omitempty"`

	// CurrentBacklog tracks the last measured stream backlog (pending + lag).
	CurrentBacklog int64 `json:"currentBacklog,omitempty"`

	// LastScaleUpTime is updated when the engine scales up; used for scale-down cooldown.
	LastScaleUpTime *metav1.Time `json:"lastScaleUpTime,omitempty"`

	// Conditions represent the current state of the RedisStreamScaler resource.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// RedisStreamScaler is the Schema for the redisstreamscalers API.
type RedisStreamScaler struct {
	metav1.TypeMeta `json:",inline"`

	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec RedisStreamScalerSpec `json:"spec"`

	// +optional
	Status RedisStreamScalerStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// RedisStreamScalerList contains a list of RedisStreamScaler.
type RedisStreamScalerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []RedisStreamScaler `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RedisStreamScaler{}, &RedisStreamScalerList{})
}
