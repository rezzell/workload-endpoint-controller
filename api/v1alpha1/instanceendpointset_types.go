package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type WorkloadKind string

const (
	WorkloadKindStatefulSet WorkloadKind = "StatefulSet"
	WorkloadKindDaemonSet   WorkloadKind = "DaemonSet"
)

type StrategyMode string

const (
	StrategyModeStaticCount StrategyMode = "StaticCount"
	StrategyModeFollowNodes StrategyMode = "FollowNodes"
)

type TLSTerminationType string

const (
	TLSTerminationEdge TLSTerminationType = "edge"
)

type InsecureEdgePolicyType string

const (
	InsecureEdgePolicyRedirect InsecureEdgePolicyType = "Redirect"
)

type WorkloadReference struct {
	// +kubebuilder:validation:Enum=StatefulSet;DaemonSet
	Kind WorkloadKind `json:"kind"`
	Name string       `json:"name"`
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

type StrategySpec struct {
	// +kubebuilder:validation:Enum=StaticCount;FollowNodes
	Mode StrategyMode `json:"mode"`
	// +optional
	// +kubebuilder:validation:Minimum=1
	Count *int32 `json:"count,omitempty"`
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
}

type ServiceTemplateSpec struct {
	// +optional
	NamePrefix string `json:"namePrefix,omitempty"`
	// +optional
	// +kubebuilder:default=7396
	Port int32 `json:"port,omitempty"`
	// +optional
	// +kubebuilder:default=7396
	TargetPort int32 `json:"targetPort,omitempty"`
}

type RouteTemplateSpec struct {
	// +optional
	NamePrefix string `json:"namePrefix,omitempty"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-.a-z0-9]*[a-z0-9])?$`
	BaseHost string `json:"baseHost"`
	// +optional
	// +kubebuilder:default=edge
	// +kubebuilder:validation:Enum=edge
	TLSTermination TLSTerminationType `json:"tlsTermination,omitempty"`
	// +optional
	// +kubebuilder:default=Redirect
	// +kubebuilder:validation:Enum=Redirect
	InsecurePolicy InsecureEdgePolicyType `json:"insecurePolicy,omitempty"`
}

type CleanupSpec struct {
	// +optional
	// +kubebuilder:default=true
	DeleteStale bool `json:"deleteStale,omitempty"`
}

type InstanceEndpointSetSpec struct {
	WorkloadRef WorkloadReference `json:"workloadRef"`
	Strategy    StrategySpec      `json:"strategy"`
	// +optional
	ServiceTemplate ServiceTemplateSpec `json:"serviceTemplate,omitempty"`
	RouteTemplate   RouteTemplateSpec   `json:"routeTemplate"`
	// +optional
	Cleanup CleanupSpec `json:"cleanup,omitempty"`
}

type EndpointStatus struct {
	Index       int32  `json:"index"`
	Host        string `json:"host"`
	ServiceName string `json:"serviceName"`
	RouteName   string `json:"routeName"`
	Phase       string `json:"phase"`
}

type InstanceEndpointSetStatus struct {
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	DesiredInstances   int32              `json:"desiredInstances,omitempty"`
	ReadyInstances     int32              `json:"readyInstances,omitempty"`
	Endpoints          []EndpointStatus   `json:"endpoints,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,shortName=ies
// +kubebuilder:printcolumn:name="Workload",type=string,JSONPath=`.spec.workloadRef.name`
// +kubebuilder:printcolumn:name="Kind",type=string,JSONPath=`.spec.workloadRef.kind`
// +kubebuilder:printcolumn:name="Desired",type=integer,JSONPath=`.status.desiredInstances`
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyInstances`
// +kubebuilder:validation:XValidation:rule="self.strategy.mode != 'StaticCount' || has(self.strategy.count)",message="strategy.count is required when strategy.mode=StaticCount"
// +kubebuilder:validation:XValidation:rule="self.workloadRef.kind != 'StatefulSet' || self.strategy.mode != 'FollowNodes'",message="StatefulSet workloads do not support FollowNodes strategy"
type InstanceEndpointSet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   InstanceEndpointSetSpec   `json:"spec,omitempty"`
	Status InstanceEndpointSetStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type InstanceEndpointSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []InstanceEndpointSet `json:"items"`
}

func init() {
	SchemeBuilder.Register(&InstanceEndpointSet{}, &InstanceEndpointSetList{})
}
