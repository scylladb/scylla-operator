// Copyright (C) 2021 ScyllaDB

package framework

import (
	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	restclient "k8s.io/client-go/rest"
)

var TestContext *TestContextType

type CleanupPolicyType string

var (
	CleanupPolicyAlways    CleanupPolicyType = "Always"
	CleanupPolicyOnSuccess CleanupPolicyType = "OnSuccess"
	CleanupPolicyNever     CleanupPolicyType = "Never"
)

type IngressController struct {
	IngressClassName  string
	Address           string
	CustomAnnotations map[string]string
}

type ScyllaClusterOptions struct {
	ExposeOptions                ExposeOptions
	StorageClassName             string
	ReactorBackend               string
	EnableParallelNodeOperations string
}

func (o *ScyllaClusterOptions) ScyllaArgs() []string {
	var args []string

	if o.ReactorBackend != "" {
		args = append(args, "--reactor-backend="+o.ReactorBackend)
	}

	return args
}

type ExposeOptions struct {
	NodeServiceType             scyllav1.NodeServiceType
	NodesBroadcastAddressType   scyllav1.BroadcastAddressType
	ClientsBroadcastAddressType scyllav1.BroadcastAddressType
}

type ObjectStorageType string

const (
	ObjectStorageTypeNone ObjectStorageType = "None"
	ObjectStorageTypeGCS  ObjectStorageType = "GCS"
	ObjectStorageTypeS3   ObjectStorageType = "S3"
)

type TestContextType struct {
	// RestConfig is the restclient.Config for the main cluster.
	// It also represents the "meta" or "control-plane" cluster in multi-datacenter setups.
	RestConfig *restclient.Config
	// WorkerRestConfigs contains a map of restclient.Configs for each worker cluster, keyed by the cluster identifier.
	// Used in multi-datacenter setups, where the control plane cluster is expected to be listed as one of the workers as well.
	WorkerRestConfigs                  map[string]*restclient.Config
	ArtifactsDir                       string
	CleanupPolicy                      CleanupPolicyType
	IngressController                  *IngressController
	ScyllaClusterOptions               *ScyllaClusterOptions
	ScyllaDBImageRef                   string
	ScyllaDBRepository                 string
	ScyllaDBVersion                    string
	ScyllaDBManagerAgentImageRef       string
	ScyllaDBUpdateFromImageRef         string
	ScyllaDBUpgradeFromImageRef        string
	ScyllaDBManagerAgentRepository     string
	ScyllaDBManagerAgentVersion        string
	WorkerClusterObjectStorageSettings map[string]ClusterObjectStorageSettings
	ClusterObjectStorageSettings       *ClusterObjectStorageSettings
	// PrivateRegistry is the private image registry the operator and its workloads were installed from. It's nil
	// unless its credentials are configured.
	PrivateRegistry *PrivateRegistry
	// NodeTuningNamespace is the namespace the operator runs node tuning in.
	NodeTuningNamespace string
	// OperatorNamespace is the namespace ScyllaDB Operator is installed into, in every cluster.
	OperatorNamespace string
	// ScyllaDBManagerNamespace is the namespace the global ScyllaDB Manager instance is installed into.
	ScyllaDBManagerNamespace string
}

// PrivateRegistry is a private image registry that requires credentials.
type PrivateRegistry struct {
	// Host is the registry host, as images refer to it.
	Host string
	// DockerConfigJSON holds the credentials for the registry in the format of a kubernetes.io/dockerconfigjson
	// Secret.
	DockerConfigJSON []byte
}
