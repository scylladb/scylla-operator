package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	configassets "github.com/scylladb/scylla-operator/assets/config"
	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	"github.com/scylladb/scylla-operator/pkg/genericclioptions"
	oslices "github.com/scylladb/scylla-operator/pkg/helpers/slices"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/spf13/cobra"
	apimachineryutilerrors "k8s.io/apimachinery/pkg/util/errors"
	apimachineryutilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/rest"
)

const (
	scyllaDBUpdateFromImageRefFlagKey  = "scylladb-update-from-image-ref"
	scyllaDBUpgradeFromImageRefFlagKey = "scylladb-upgrade-from-image-ref"
)

type IngressControllerOptions struct {
	Address           string
	IngressClassName  string
	CustomAnnotations map[string]string
}

type ScyllaClusterOptions struct {
	NodeServiceType              string
	NodesBroadcastAddressType    string
	ClientsBroadcastAddressType  string
	StorageClassName             string
	ReactorBackend               string
	EnableParallelNodeOperations string
}

var supportedNodeServiceTypes = []scyllav1.NodeServiceType{
	scyllav1.NodeServiceTypeHeadless,
	scyllav1.NodeServiceTypeClusterIP,
}

var supportedBroadcastAddressTypes = []scyllav1.BroadcastAddressType{
	scyllav1.BroadcastAddressTypePodIP,
	scyllav1.BroadcastAddressTypeServiceClusterIP,
}

var supportedReactorBackends = []string{
	"io_uring",
	"linux-aio",
}

var supportedEnableParallelNodeOperationsValues = []string{
	"true",
	"false",
}

type TestFrameworkOptions struct {
	genericclioptions.MultiDatacenterClientConfig
	ObjectStorageOptions

	ArtifactsDir                 string
	OperatorNamespace            string
	ScyllaDBManagerNamespace     string
	CleanupPolicyUntyped         string
	CleanupPolicy                framework.CleanupPolicyType
	IngressController            *IngressControllerOptions
	ScyllaClusterOptionsUntyped  *ScyllaClusterOptions
	scyllaClusterOptions         *framework.ScyllaClusterOptions
	ScyllaDBImageRef             string
	ScyllaDBManagerAgentImageRef string
	ScyllaDBUpdateFromImageRef   string
	ScyllaDBUpgradeFromImageRef  string
	PrivateRegistryDockerConfig  string
	NodeTuningNamespace          string
	DryRun                       bool
}

func NewTestFrameworkOptions(streams genericclioptions.IOStreams, userAgent string) *TestFrameworkOptions {
	return &TestFrameworkOptions{
		MultiDatacenterClientConfig: genericclioptions.NewMultiDatacenterClientConfig(userAgent),
		ArtifactsDir:                "",
		OperatorNamespace:           "scylla-operator",
		ScyllaDBManagerNamespace:    naming.DefaultGlobalScyllaDBManagerNamespace,
		CleanupPolicyUntyped:        string(framework.CleanupPolicyAlways),
		IngressController:           &IngressControllerOptions{},
		ScyllaClusterOptionsUntyped: &ScyllaClusterOptions{
			NodeServiceType:              string(scyllav1.NodeServiceTypeHeadless),
			NodesBroadcastAddressType:    string(scyllav1.BroadcastAddressTypePodIP),
			ClientsBroadcastAddressType:  string(scyllav1.BroadcastAddressTypePodIP),
			StorageClassName:             "",
			ReactorBackend:               "", // Leaving empty to rely on ScyllaDB default.
			EnableParallelNodeOperations: "", // Leaving empty to rely on the operator's default.
		},
		ObjectStorageOptions:         NewObjectStorageOptions(),
		ScyllaDBImageRef:             framework.ScyllaDBImageRefForVersion(configassets.Project.Operator.ScyllaDBVersion),
		ScyllaDBManagerAgentImageRef: fmt.Sprintf("%s:%s", configassets.ScyllaDBManagerAgentImageRepository, configassets.Project.Operator.ScyllaDBManagerAgentVersion),
		NodeTuningNamespace:          naming.DefaultScyllaOperatorNodeTuningNamespace,
	}
}

func (o *TestFrameworkOptions) AddFlags(cmd *cobra.Command) {
	o.MultiDatacenterClientConfig.AddFlags(cmd)
	o.ObjectStorageOptions.AddFlags(cmd)

	cmd.PersistentFlags().StringVarP(&o.ArtifactsDir, "artifacts-dir", "", o.ArtifactsDir, "A directory for storing test artifacts. No data is collected until set.")
	cmd.PersistentFlags().StringVarP(&o.OperatorNamespace, "operator-namespace", "", o.OperatorNamespace, "Namespace ScyllaDB Operator is installed into, in every cluster.")
	cmd.PersistentFlags().StringVarP(&o.ScyllaDBManagerNamespace, "scylladb-manager-namespace", "", o.ScyllaDBManagerNamespace, "Namespace the global ScyllaDB Manager instance is installed into.")
	cmd.PersistentFlags().StringVarP(&o.CleanupPolicyUntyped, "delete-namespace-policy", "", o.CleanupPolicyUntyped, fmt.Sprintf("Namespace deletion policy. Allowed values are [%s].", strings.Join(
		[]string{
			string(framework.CleanupPolicyAlways),
			string(framework.CleanupPolicyNever),
			string(framework.CleanupPolicyOnSuccess),
		},
		", ",
	)))
	apimachineryutilruntime.Must(cmd.PersistentFlags().MarkDeprecated("delete-namespace-policy", "--delete-namespace-policy is deprecated - please use --cleanup-policy instead"))
	cmd.PersistentFlags().StringVarP(&o.CleanupPolicyUntyped, "cleanup-policy", "", o.CleanupPolicyUntyped, fmt.Sprintf("Cleanup policy. Allowed values are [%s].", strings.Join(
		[]string{
			string(framework.CleanupPolicyAlways),
			string(framework.CleanupPolicyNever),
			string(framework.CleanupPolicyOnSuccess),
		},
		", ",
	)))
	cmd.PersistentFlags().StringVarP(&o.IngressController.Address, "ingress-controller-address", "", o.IngressController.Address, "Overrides destination address when sending testing data to applications behind ingresses.")
	cmd.PersistentFlags().StringVarP(&o.IngressController.IngressClassName, "ingress-controller-ingress-class-name", "", o.IngressController.IngressClassName, "Ingress class name under which ingress controller is registered")
	cmd.PersistentFlags().StringToStringVarP(&o.IngressController.CustomAnnotations, "ingress-controller-custom-annotations", "", o.IngressController.CustomAnnotations, "Custom annotations required by the ingress controller")
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.NodeServiceType, "scyllacluster-node-service-type", "", o.ScyllaClusterOptionsUntyped.NodeServiceType, fmt.Sprintf("Kubernetes service type that the ScyllaCluster nodes are exposed with. Allowed values are [%s].", strings.Join(
		oslices.ConvertSlice(supportedNodeServiceTypes, oslices.ToString[scyllav1.NodeServiceType]),
		", ",
	)))
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.NodesBroadcastAddressType, "scyllacluster-nodes-broadcast-address-type", "", o.ScyllaClusterOptionsUntyped.NodesBroadcastAddressType, fmt.Sprintf("Type of address that the ScyllaCluster nodes broadcast for communication with other nodes. Allowed values are [%s].", strings.Join(
		oslices.ConvertSlice(supportedBroadcastAddressTypes, oslices.ToString[scyllav1.BroadcastAddressType]),
		", ",
	)))
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.ClientsBroadcastAddressType, "scyllacluster-clients-broadcast-address-type", "", o.ScyllaClusterOptionsUntyped.ClientsBroadcastAddressType, fmt.Sprintf("Type of address that the ScyllaCluster nodes broadcast for communication with clients. Allowed values are [%s].", strings.Join(
		oslices.ConvertSlice(supportedBroadcastAddressTypes, oslices.ToString[scyllav1.BroadcastAddressType]),
		", ",
	)))
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.StorageClassName, "scyllacluster-storageclass-name", "", o.ScyllaClusterOptionsUntyped.StorageClassName, fmt.Sprintf("Name of the StorageClass to request for ScyllaCluster storage."))
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.ReactorBackend, "scyllacluster-reactor-backend", "", o.ScyllaClusterOptionsUntyped.ReactorBackend, fmt.Sprintf("Name of the reactor backend to use for ScyllaCluster."))
	cmd.PersistentFlags().StringVarP(&o.ScyllaClusterOptionsUntyped.EnableParallelNodeOperations, "scyllacluster-enable-parallel-node-operations", "", o.ScyllaClusterOptionsUntyped.EnableParallelNodeOperations, fmt.Sprintf("Whether to enable parallel node operations on ScyllaClusters and ScyllaDBDatacenters created by tests. Leave empty to rely on the operator's defaulting. Allowed values are [%s].", strings.Join(
		supportedEnableParallelNodeOperationsValues,
		", ",
	)))
	cmd.PersistentFlags().StringVarP(&o.ScyllaDBImageRef, "scylladb-image-ref", "", o.ScyllaDBImageRef, "Image reference of ScyllaDB to use.")
	cmd.PersistentFlags().StringVarP(&o.ScyllaDBManagerAgentImageRef, "scylladb-manager-agent-image-ref", "", o.ScyllaDBManagerAgentImageRef, "Image reference of ScyllaDB Manager Agent to use.")
	cmd.PersistentFlags().StringVarP(&o.ScyllaDBUpdateFromImageRef, scyllaDBUpdateFromImageRefFlagKey, "", o.ScyllaDBUpdateFromImageRef, "Image reference of ScyllaDB to update from. Empty finds the highest lower version of the same minor in the default repository, and skips the update tests when there is none.")
	cmd.PersistentFlags().StringVarP(&o.NodeTuningNamespace, "node-tuning-namespace", "", o.NodeTuningNamespace, "Namespace the operator runs node tuning in, as set by its --node-tuning-namespace flag.")
	cmd.PersistentFlags().StringVarP(&o.PrivateRegistryDockerConfig, "private-registry-docker-config-path", "", o.PrivateRegistryDockerConfig, "Path to a Docker config JSON file with the credentials for the private image registry the operator and its workloads are installed from. It must have credentials for exactly one registry.")
	cmd.PersistentFlags().StringVarP(&o.ScyllaDBUpgradeFromImageRef, scyllaDBUpgradeFromImageRefFlagKey, "", o.ScyllaDBUpgradeFromImageRef, "Image reference of ScyllaDB to upgrade from. Empty finds the highest version of the nearest lower minor in the default repository, and skips the upgrade tests when there is none.")
}

func (o *TestFrameworkOptions) Validate(args []string) error {
	var errors []error

	// In dry-run mode no spec body executes, so client configs aren't accessed.
	// Skip validating them so dry-run can run without a kubeconfig.
	if !o.DryRun {
		err := o.MultiDatacenterClientConfig.Validate()
		if err != nil {
			errors = append(errors, err)
		}
	}

	switch p := framework.CleanupPolicyType(o.CleanupPolicyUntyped); p {
	case framework.CleanupPolicyAlways,
		framework.CleanupPolicyOnSuccess,
		framework.CleanupPolicyNever:
	default:
		errors = append(errors, fmt.Errorf("invalid DeleteTestingNSPolicy: %q", p))
	}

	if !oslices.ContainsItem(supportedNodeServiceTypes, scyllav1.NodeServiceType(o.ScyllaClusterOptionsUntyped.NodeServiceType)) {
		errors = append(errors, fmt.Errorf("invalid scyllacluster-node-service-type: %q", o.ScyllaClusterOptionsUntyped.NodeServiceType))
	}

	if !oslices.ContainsItem(supportedBroadcastAddressTypes, scyllav1.BroadcastAddressType(o.ScyllaClusterOptionsUntyped.NodesBroadcastAddressType)) {
		errors = append(errors, fmt.Errorf("invalid scyllacluster-nodes-broadcast-address-type: %q", o.ScyllaClusterOptionsUntyped.NodesBroadcastAddressType))
	}

	if !oslices.ContainsItem(supportedBroadcastAddressTypes, scyllav1.BroadcastAddressType(o.ScyllaClusterOptionsUntyped.ClientsBroadcastAddressType)) {
		errors = append(errors, fmt.Errorf("invalid scyllacluster-clients-broadcast-address-type: %q", o.ScyllaClusterOptionsUntyped.ClientsBroadcastAddressType))
	}

	if backend := o.ScyllaClusterOptionsUntyped.ReactorBackend; backend != "" && !oslices.ContainsItem(supportedReactorBackends, backend) {
		errors = append(errors, fmt.Errorf("invalid scyllacluster-reactor-backend: %q", o.ScyllaClusterOptionsUntyped.ReactorBackend))
	}

	if enableParallelNodeOperations := o.ScyllaClusterOptionsUntyped.EnableParallelNodeOperations; enableParallelNodeOperations != "" && !oslices.ContainsItem(supportedEnableParallelNodeOperationsValues, enableParallelNodeOperations) {
		errors = append(errors, fmt.Errorf("invalid scyllacluster-enable-parallel-node-operations: %q", o.ScyllaClusterOptionsUntyped.EnableParallelNodeOperations))
	}

	if _, _, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBImageRef); err != nil {
		errors = append(errors, fmt.Errorf("invalid scylladb-image-ref format: %q: %w", o.ScyllaDBImageRef, err))
	}

	if _, _, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBManagerAgentImageRef); err != nil {
		errors = append(errors, fmt.Errorf("invalid scylladb-manager-agent-image-ref format: %q: %w", o.ScyllaDBManagerAgentImageRef, err))
	}

	if len(o.ScyllaDBUpdateFromImageRef) > 0 {
		if _, _, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBUpdateFromImageRef); err != nil {
			errors = append(errors, fmt.Errorf("invalid scylladb-update-from-image-ref format: %q: %w", o.ScyllaDBUpdateFromImageRef, err))
		}
	}

	if len(o.ScyllaDBUpgradeFromImageRef) > 0 {
		if _, _, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBUpgradeFromImageRef); err != nil {
			errors = append(errors, fmt.Errorf("invalid scylladb-upgrade-from-image-ref format: %q: %w", o.ScyllaDBUpgradeFromImageRef, err))
		}
	}

	if len(o.ArtifactsDir) > 0 {
		_, err := os.Stat(o.ArtifactsDir)
		if err != nil {
			if os.IsNotExist(err) {
				errors = append(errors, fmt.Errorf("artifacts directory %q does not exist", o.ArtifactsDir))
			} else {
				errors = append(errors, fmt.Errorf("can't inspect artifacts directory %q", o.ArtifactsDir))
			}
		}
	}

	return apimachineryutilerrors.NewAggregate(errors)
}

func (o *TestFrameworkOptions) Complete(args []string) error {
	// In dry-run mode no spec body executes, so client configs aren't accessed.
	// Skip completing them so dry-run can run without a kubeconfig.
	if !o.DryRun {
		if err := o.MultiDatacenterClientConfig.Complete(); err != nil {
			return fmt.Errorf("can't complete multi-datacenter client config: %w", err)
		}
	}
	if err := o.ObjectStorageOptions.Complete(); err != nil {
		return fmt.Errorf("can't complete object storage options: %w", err)
	}

	o.CleanupPolicy = framework.CleanupPolicyType(o.CleanupPolicyUntyped)

	// Trim spaces so we can reason later if the dir is set or not
	o.ArtifactsDir = strings.TrimSpace(o.ArtifactsDir)

	o.scyllaClusterOptions = &framework.ScyllaClusterOptions{
		ExposeOptions: framework.ExposeOptions{
			NodeServiceType:             scyllav1.NodeServiceType(o.ScyllaClusterOptionsUntyped.NodeServiceType),
			NodesBroadcastAddressType:   scyllav1.BroadcastAddressType(o.ScyllaClusterOptionsUntyped.NodesBroadcastAddressType),
			ClientsBroadcastAddressType: scyllav1.BroadcastAddressType(o.ScyllaClusterOptionsUntyped.ClientsBroadcastAddressType),
		},
		StorageClassName:             o.ScyllaClusterOptionsUntyped.StorageClassName,
		ReactorBackend:               o.ScyllaClusterOptionsUntyped.ReactorBackend,
		EnableParallelNodeOperations: o.ScyllaClusterOptionsUntyped.EnableParallelNodeOperations,
	}

	workerRestConfigs := make(map[string]*rest.Config, len(o.WorkerClientConfigs))
	for worker, config := range o.WorkerClientConfigs {
		workerRestConfigs[worker] = config.RestConfig
	}

	scyllaDBRepository, scyllaDBVersion, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBImageRef)
	if err != nil {
		return fmt.Errorf("can't parse ScyllaDB image ref %q: %w", o.ScyllaDBImageRef, err)
	}

	scyllaDBManagerAgentRepository, scyllaDBManagerAgentVersion, err := framework.ImageRefToRepositoryVersion(o.ScyllaDBManagerAgentImageRef)
	if err != nil {
		return fmt.Errorf("can't parse ScyllaDB Manager Agent image ref %q: %w", o.ScyllaDBManagerAgentImageRef, err)
	}

	var privateRegistry *framework.PrivateRegistry
	if len(o.PrivateRegistryDockerConfig) > 0 {
		privateRegistry, err = readPrivateRegistry(o.PrivateRegistryDockerConfig)
		if err != nil {
			return fmt.Errorf("can't read private registry credentials: %w", err)
		}
	}

	framework.TestContext = &framework.TestContextType{
		RestConfig:                         o.ClientConfig.RestConfig,
		WorkerRestConfigs:                  workerRestConfigs,
		ArtifactsDir:                       o.ArtifactsDir,
		OperatorNamespace:                  o.OperatorNamespace,
		ScyllaDBManagerNamespace:           o.ScyllaDBManagerNamespace,
		CleanupPolicy:                      o.CleanupPolicy,
		ScyllaClusterOptions:               o.scyllaClusterOptions,
		ScyllaDBImageRef:                   o.ScyllaDBImageRef,
		ScyllaDBRepository:                 scyllaDBRepository,
		ScyllaDBVersion:                    scyllaDBVersion,
		ScyllaDBManagerAgentImageRef:       o.ScyllaDBManagerAgentImageRef,
		ScyllaDBUpdateFromImageRef:         o.ScyllaDBUpdateFromImageRef,
		ScyllaDBUpgradeFromImageRef:        o.ScyllaDBUpgradeFromImageRef,
		ScyllaDBManagerAgentRepository:     scyllaDBManagerAgentRepository,
		ScyllaDBManagerAgentVersion:        scyllaDBManagerAgentVersion,
		ClusterObjectStorageSettings:       o.ClusterObjectStorageSettings,
		WorkerClusterObjectStorageSettings: o.WorkerClusterObjectStorageSettings,
		PrivateRegistry:                    privateRegistry,
		NodeTuningNamespace:                o.NodeTuningNamespace,
	}

	if o.IngressController != nil {
		framework.TestContext.IngressController = &framework.IngressController{
			Address:           o.IngressController.Address,
			IngressClassName:  o.IngressController.IngressClassName,
			CustomAnnotations: o.IngressController.CustomAnnotations,
		}
	}

	return nil
}

// readPrivateRegistry reads a Docker config JSON file with the credentials for a single registry.
func readPrivateRegistry(path string) (*framework.PrivateRegistry, error) {
	dockerConfigJSON, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("can't read file %q: %w", path, err)
	}

	dockerConfig := struct {
		Auths map[string]json.RawMessage `json:"auths"`
	}{}
	err = json.Unmarshal(dockerConfigJSON, &dockerConfig)
	if err != nil {
		return nil, fmt.Errorf("can't parse file %q: %w", path, err)
	}

	if len(dockerConfig.Auths) != 1 {
		return nil, fmt.Errorf("file %q has credentials for %d registries, expected exactly 1", path, len(dockerConfig.Auths))
	}

	var host string
	for h := range dockerConfig.Auths {
		host = h
	}
	// A key can also be a URL, e.g. https://registry.example.com/v1/, while image references only name the host.
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")

	return &framework.PrivateRegistry{
		Host:             host,
		DockerConfigJSON: dockerConfigJSON,
	}, nil
}
