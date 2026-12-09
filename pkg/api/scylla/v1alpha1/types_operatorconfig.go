// Copyright (C) 2021 ScyllaDB

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type ScyllaOperatorConfigSpec struct {
	// scyllaUtilsImage is a ScyllaDB image used for running ScyllaDB utilities.
	ScyllaUtilsImage string `json:"scyllaUtilsImage"`

	// unsupportedBashToolsImageOverride allows to adjust a generic Bash image with extra tools used by the operator
	// for auxiliary purposes.
	// Setting this field renders your cluster unsupported. Use at your own risk.
	// +optional
	UnsupportedBashToolsImageOverride *string `json:"unsupportedBashToolsImageOverride,omitempty"`

	// unsupportedGrafanaImageOverride allows to adjust Grafana image used by the operator
	// for testing, dev or emergencies.
	// Setting this field renders your cluster unsupported. Use at your own risk.
	// +optional
	UnsupportedGrafanaImageOverride *string `json:"unsupportedGrafanaImageOverride,omitempty"`

	// unsupportedPrometheusVersionOverride allows to adjust Prometheus version used by the operator
	// for testing, dev or emergencies.
	// Setting this field renders your cluster unsupported. Use at your own risk.
	// +optional
	UnsupportedPrometheusVersionOverride *string `json:"unsupportedPrometheusVersionOverride,omitempty"`

	// configuredClusterDomain allows users to set the configured Kubernetes cluster domain explicitly, instead of letting Scylla Operator automatically discover it.
	// +optional
	ConfiguredClusterDomain *string `json:"configuredClusterDomain,omitempty"`

	// scyllaDBNodeExporterImage is the node-exporter image used by the operator to collect node metrics from ScyllaDB Pods.
	// +optional
	ScyllaDBNodeExporterImage *string `json:"scyllaDBNodeExporterImage,omitempty"`

	// nodeTuningImagePullSecrets is an optional list of references to Secrets used for pulling the images of node tuning
	// Pods. These are the Pods of the node setup DaemonSet that the operator creates for a NodeConfig, and the Pods of
	// the Jobs that those Pods create to tune their node and the ScyllaDB containers running on it.
	// The Secrets have to be in the namespace where node tuning runs.
	// It doesn't apply to any other Pods the operator creates. ScyllaDB Pods use the image pull secrets of their
	// ScyllaDBDatacenter.
	// +optional
	NodeTuningImagePullSecrets []LocalObjectReference `json:"nodeTuningImagePullSecrets,omitempty"`
}

type ScyllaOperatorConfigStatus struct {
	// observedGeneration is the most recent generation observed for this ScyllaOperatorConfig. It corresponds to the
	// ScyllaOperatorConfig's generation, which is updated on mutation by the API Server.
	// +optional
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// conditions hold conditions describing ScyllaOperatorConfig state.
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// scyllaDBUtilsImage is the ScyllaDB image used for running ScyllaDB utilities.
	// +optional
	ScyllaDBUtilsImage *string `json:"scyllaDBUtilsImage"`

	// bashToolsImage is a generic Bash image with extra tools used by the operator for auxiliary purposes.
	// +optional
	BashToolsImage *string `json:"bashToolsImage,omitempty"`

	// grafanaImage is the image used by the operator to create a Grafana instance.
	// +optional
	GrafanaImage *string `json:"grafanaImage,omitempty"`

	// prometheusVersion is the Prometheus version used by the operator to create a Prometheus instance.
	// +optional
	PrometheusVersion *string `json:"prometheusVersion"`

	// clusterDomain is the Kubernetes cluster domain used by the Scylla Operator.
	ClusterDomain *string `json:"clusterDomain,omitempty"`

	// scyllaDBNodeExporterImage is the node-exporter image used by the operator to collect node metrics from ScyllaDB Pods.
	// +optional
	ScyllaDBNodeExporterImage *string `json:"scyllaDBNodeExporterImage,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion
// +kubebuilder:resource:path=scyllaoperatorconfigs,scope=Cluster
// +genclient
// +genclient:nonNamespaced
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"

// ScyllaOperatorConfig describes the Scylla Operator configuration.
type ScyllaOperatorConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// spec defines the desired state of the operator.
	Spec ScyllaOperatorConfigSpec `json:"spec,omitempty"`

	// status defines the observed state of the operator.
	Status ScyllaOperatorConfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

type ScyllaOperatorConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ScyllaOperatorConfig `json:"items"`
}
