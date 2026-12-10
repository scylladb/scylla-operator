package operator

import (
	"os"
	"reflect"
	"sort"
	"testing"

	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	"github.com/scylladb/scylla-operator/pkg/client/scylla/clientset/versioned/fake"
	"github.com/scylladb/scylla-operator/pkg/cmdutil"
	"github.com/scylladb/scylla-operator/pkg/genericclioptions"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestListScyllaClustersWithNonRFC1123SubdomainTaskNames(t *testing.T) {
	tt := []struct {
		name            string
		objects         []runtime.Object
		expectedInvalid []string
		expectedErr     error
	}{
		{
			name:            "no ScyllaClusters returns empty result",
			objects:         nil,
			expectedInvalid: nil,
			expectedErr:     nil,
		},
		{
			name: "ScyllaCluster with valid task names returns empty result",
			objects: []runtime.Object{
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-1",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Repairs: []scyllav1.RepairTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "valid-repair"}},
						},
						Backups: []scyllav1.BackupTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "valid-backup"}},
						},
					},
				},
			},
			expectedInvalid: nil,
			expectedErr:     nil,
		},
		{
			name: "ScyllaCluster with invalid repair task name is reported",
			objects: []runtime.Object{
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-1",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Repairs: []scyllav1.RepairTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "INVALID_REPAIR"}},
						},
					},
				},
			},
			expectedInvalid: []string{"ns-1/cluster-1"},
			expectedErr:     nil,
		},
		{
			name: "ScyllaCluster with invalid backup task name is reported",
			objects: []runtime.Object{
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-1",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Backups: []scyllav1.BackupTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "INVALID_BACKUP"}},
						},
					},
				},
			},
			expectedInvalid: []string{"ns-1/cluster-1"},
			expectedErr:     nil,
		},
		{
			name: "multiple ScyllaClusters with mixed valid and invalid task names returns only invalid refs",
			objects: []runtime.Object{
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "valid-cluster",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Repairs: []scyllav1.RepairTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "valid-repair"}},
						},
						Backups: []scyllav1.BackupTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "valid-backup"}},
						},
					},
				},
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "invalid-cluster-1",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Repairs: []scyllav1.RepairTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "INVALID"}},
						},
					},
				},
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "invalid-cluster-2",
						Namespace: "ns-2",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Backups: []scyllav1.BackupTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "ALSO_INVALID"}},
						},
					},
				},
			},
			expectedInvalid: []string{"ns-1/invalid-cluster-1", "ns-2/invalid-cluster-2"},
			expectedErr:     nil,
		},
		{
			name: "ScyllaCluster with both invalid repair and backup task names appears only once",
			objects: []runtime.Object{
				&scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-1",
						Namespace: "ns-1",
					},
					Spec: scyllav1.ScyllaClusterSpec{
						Repairs: []scyllav1.RepairTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "INVALID_REPAIR"}},
						},
						Backups: []scyllav1.BackupTaskSpec{
							{TaskSpec: scyllav1.TaskSpec{Name: "INVALID_BACKUP"}},
						},
					},
				},
			},
			expectedInvalid: []string{"ns-1/cluster-1"},
			expectedErr:     nil,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			fakeClient := fake.NewSimpleClientset(tc.objects...)

			got, err := listScyllaClustersWithNonRFC1123SubdomainTaskNames(t.Context(), fakeClient.ScyllaV1())
			if !reflect.DeepEqual(err, tc.expectedErr) {
				t.Errorf("expected error %v, got %v", tc.expectedErr, err)
			}

			sort.Strings(got)
			sort.Strings(tc.expectedInvalid)

			if !reflect.DeepEqual(got, tc.expectedInvalid) {
				t.Errorf("expected invalid refs %v, got %v", tc.expectedInvalid, got)
			}
		})
	}
}

func TestOperatorCmdGlobalScyllaDBManagerNamespace(t *testing.T) {
	tt := []struct {
		name              string
		args              []string
		env               map[string]string
		expectedNamespace string
		expectedErr       string
	}{
		{
			name:              "defaults to scylla-manager",
			expectedNamespace: "scylla-manager",
			expectedErr:       "",
		},
		{
			name:              "is read from the flag",
			args:              []string{"--global-scylladb-manager-namespace=my-scylla-manager"},
			expectedNamespace: "my-scylla-manager",
			expectedErr:       "",
		},
		{
			name: "is read from the environment variable OLM Subscriptions set",
			env: map[string]string{
				"SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE": "my-scylla-manager",
			},
			expectedNamespace: "my-scylla-manager",
			expectedErr:       "",
		},
		{
			name:              "rejects a namespace that isn't a DNS-1123 label",
			args:              []string{"--global-scylladb-manager-namespace=My_Scylla_Manager"},
			expectedNamespace: "My_Scylla_Manager",
			expectedErr:       `invalid global ScyllaDB Manager namespace "My_Scylla_Manager": a lowercase RFC 1123 label must consist of lower case alphanumeric characters or '-', and must start and end with an alphanumeric character (e.g. 'my-name',  or '123-abc', regex used for validation is '[a-z0-9]([-a-z0-9]*[a-z0-9])?')`,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			// The variable may be set where the tests run. t.Setenv restores it afterwards.
			t.Setenv("SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE", "")
			if err := os.Unsetenv("SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE"); err != nil {
				t.Fatalf("can't unset environment variable: %v", err)
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			o := NewOperatorOptions(genericclioptions.IOStreams{})
			o.OperatorImage = "scylladb/scylla-operator:latest"
			cmd := &cobra.Command{}
			o.AddFlags(cmd)

			err := cmd.ParseFlags(tc.args)
			if err != nil {
				t.Fatalf("can't parse flags: %v", err)
			}
			err = cmdutil.ReadFlagsFromEnv(naming.OperatorEnvVarPrefix, cmd)
			if err != nil {
				t.Fatalf("can't read flags from env: %v", err)
			}

			if o.GlobalScyllaDBManagerNamespace != tc.expectedNamespace {
				t.Errorf("expected namespace %q, got %q", tc.expectedNamespace, o.GlobalScyllaDBManagerNamespace)
			}

			var gotErr string
			err = o.Validate()
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != tc.expectedErr {
				t.Errorf("expected error %q, got %q", tc.expectedErr, gotErr)
			}
		})
	}
}
