package tests

import (
	"fmt"

	versioncmd "github.com/scylladb/scylla-operator/pkg/cmd/version"
	"github.com/scylladb/scylla-operator/pkg/cmdutil"
	"github.com/scylladb/scylla-operator/pkg/genericclioptions"
	ginkgotest "github.com/scylladb/scylla-operator/pkg/test/ginkgo"
	_ "github.com/scylladb/scylla-operator/test/e2e" // Include suites
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/spf13/cobra"
	"go.uber.org/automaxprocs/maxprocs"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	"k8s.io/klog/v2"
	"k8s.io/kubectl/pkg/util/templates"
)

const (
	EnvVarPrefix               = "SCYLLA_OPERATOR_TESTS_"
	defaultParallelParallelism = 8
	defaultSerialParallelism   = 1
)

// Suites is the canonical list of scylla-operator test suites.
// Each suite (other than "all") declares membership through a single Ginkgo label.
var Suites = ginkgotest.TestSuites{
	{
		Name: "all",
		Description: templates.LongDesc(`
		Runs all tests.`,
		),
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "scylla-operator/conformance/parallel",
		Description: templates.LongDesc(`
		Tests that can be run in parallel.
		`),
		LabelFilter:        framework.SuiteParallelLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "scylla-operator/conformance/parallel/openshift",
		Description: templates.LongDesc(`
		Tests that can be run in parallel on an OpenShift cluster.
		`),
		LabelFilter:        framework.SuiteParallelOpenShiftLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "scylla-operator/conformance/serial",
		Description: templates.LongDesc(`
		Tests that must be run serially.
		`),
		LabelFilter:        framework.SuiteSerialLabelName,
		DefaultParallelism: defaultSerialParallelism,
	},
	{
		Name: "scylla-operator/conformance/multi-datacenter-parallel",
		Description: templates.LongDesc(`
		Tests for multi-datacenter setups that can be run in parallel.
		`),
		LabelFilter:        framework.SuiteMultiDatacenterParallelLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "scylla-operator/conformance/parallel-ipv6",
		Description: templates.LongDesc(`
		Tests that ensure Scylla Operator is working properly with IPv6 and dual-stack networking.
		`),
		LabelFilter:        framework.SuiteParallelIPv6LabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/smoke",
		Description: templates.LongDesc(`
		A minimal set of tests verifying that an installed operator works: admission, defaulting and a ScyllaCluster
		rollout. Runs on kind clusters.
		`),
		LabelFilter:        framework.SuiteKindSmokeLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/connectivity",
		Description: templates.LongDesc(`
		Tests of how clients and nodes reach ScyllaDB: Services, Ingresses, ports, Alternator, TLS and authentication.
		Runs on kind clusters.
		`),
		LabelFilter:        framework.SuiteKindConnectivityLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/lifecycle",
		Description: templates.LongDesc(`
		Tests of the lifecycle of ScyllaDB nodes without a topology change: updates, upgrades, restarts, graceful
		termination and evictions. Runs on kind clusters.
		`),
		LabelFilter:        framework.SuiteKindLifecycleLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/cluster-topology",
		Description: templates.LongDesc(`
		Tests of single-DC cluster topology operations: scaling, node replacement, re-bootstrap and cleanup. Runs on
		kind clusters.
		`),
		LabelFilter:        framework.SuiteKindClusterTopologyLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/scylladb-manager",
		Description: templates.LongDesc(`
		Tests of the ScyllaDB Manager integration. Runs on kind clusters.
		`),
		LabelFilter:        framework.SuiteKindScyllaDBManagerLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/scylladb-monitoring",
		Description: templates.LongDesc(`
		Tests of ScyllaDBMonitoring. Runs on kind clusters.
		`),
		LabelFilter:        framework.SuiteKindScyllaDBMonitoringLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/private-registry",
		Description: templates.LongDesc(`
		Tests verifying that workloads the operator creates pull their images from a private registry that requires
		credentials. Runs on kind clusters. They expect the operator and everything it runs to be installed from that
		registry and its credentials to be passed with --private-registry-docker-config-path.
		`),
		LabelFilter:        framework.SuiteKindPrivateRegistryLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
	{
		Name: "kind/multi-datacenter",
		Description: templates.LongDesc(`
		Tests of multi-datacenter setups. Runs on a single kind cluster that every worker cluster entry points at.
		`),
		LabelFilter:        framework.SuiteKindMultiDatacenterLabelName,
		DefaultParallelism: defaultParallelParallelism,
	},
}

func NewTestsCommand(streams genericclioptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use: "scylla-operator-tests",
		Long: templates.LongDesc(`
		Scylla operator tests

		This command verifies behavior of an scylla-operator by running remote tests on a Kubernetes cluster.
		`),

		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			_, err := maxprocs.Set(maxprocs.Logger(func(format string, v ...interface{}) {
				klog.V(2).Infof(format, v)
			}))
			if err != nil {
				return fmt.Errorf("can't set maxproc: %w", err)
			}

			err = cmdutil.ReadFlagsFromEnv(EnvVarPrefix, cmd)
			if err != nil {
				return fmt.Errorf("can't read flags from env: %w", err)
			}

			return nil
		},

		SilenceUsage:  true,
		SilenceErrors: true,
	}

	userAgent := "scylla-operator-e2e"
	cmd.AddCommand(versioncmd.NewCmd(streams))
	cmd.AddCommand(NewRunCommand(streams, Suites, userAgent))
	cmd.AddCommand(NewListSuitesCommand(streams, Suites))

	// TODO: wrap help func for the root command and every subcommand to add a line about automatic env vars and the prefix.

	cmdutil.InstallKlog(cmd)

	utilfeature.DefaultMutableFeatureGate.AddFlag(cmd.PersistentFlags())

	return cmd
}
