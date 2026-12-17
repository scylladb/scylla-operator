// Copyright (C) 2024 ScyllaDB

package scyllacluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gocql/gocql"
	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	"github.com/scylladb/scylla-manager/v3/pkg/managerclient"
	"github.com/scylladb/scylla-manager/v3/pkg/util/uuid"
	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/pointer"
	scyllafixture "github.com/scylladb/scylla-operator/test/e2e/fixture/scylla"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/scylladb/scylla-operator/test/e2e/utils"
	"github.com/scylladb/scylla-operator/test/e2e/utils/verification"
	scyllaclusterverification "github.com/scylladb/scylla-operator/test/e2e/utils/verification/scyllacluster"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	apimachineryutilrand "k8s.io/apimachinery/pkg/util/rand"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
)

var _ = g.Describe("Scylla Manager integration", framework.SuiteParallel, framework.SuiteParallelOpenShift, framework.SuiteKindScyllaDBManager, func() {
	var f *framework.Framework

	g.BeforeEach(func(ctx context.Context) {
		f = framework.NewFramework(ctx, "scyllacluster")
	})

	// The object storage backend is determined by the settings passed to the test framework: the credentials
	// type selects how the agent is set up (GCS service account key or S3 credentials, optionally with a custom
	// agent config, e.g. an S3 endpoint override - for kind minio) and, together with the bucket name, the backup
	// location ("gcs:<bucket>" or "s3:<bucket>"). The test itself is agnostic to the specific storage provider.
	g.It("should register cluster, sync backup tasks and support manual restore procedure", func(ctx g.SpecContext) {
		sourceSC := f.GetDefaultScyllaCluster()
		sourceSC.Spec.Datacenter.Racks[0].Members = 1

		objectStorageSettings, ok := f.GetClusterObjectStorageSettings()
		o.Expect(ok).To(o.BeTrue(), "cluster object storage settings must be configured for this test")

		setUpObjectStorageCredentials(ctx, f.Namespace(), f.Client, sourceSC, objectStorageSettings)

		objectStorageLocation := utils.LocationForScyllaManager(objectStorageSettings)

		framework.By("Creating source ScyllaCluster")
		sourceSC, err := f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Create(ctx, sourceSC, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for source ScyllaCluster to roll out (RV=%s)", sourceSC.ResourceVersion)
		sourceScyllaClusterRolloutCtx, sourceScyllaClusterRolloutCtxCancel := utils.ContextForRollout(ctx, sourceSC)
		defer sourceScyllaClusterRolloutCtxCancel()
		sourceSC, err = controllerhelpers.WaitForScyllaClusterState(sourceScyllaClusterRolloutCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sourceSC.Namespace), sourceSC.Name, controllerhelpers.WaitForStateOptions{}, utils.IsScyllaClusterRolledOut)
		o.Expect(err).NotTo(o.HaveOccurred())

		scyllaclusterverification.Verify(ctx, f.KubeClient(), f.ScyllaClient(), sourceSC)
		scyllaclusterverification.WaitForFullQuorum(ctx, f.KubeClient().CoreV1(), sourceSC)

		sourceHosts, err := utils.GetBroadcastRPCAddresses(ctx, f.KubeClient().CoreV1(), sourceSC)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sourceHosts).To(o.HaveLen(int(utils.GetMemberCount(sourceSC))))
		di := verification.InsertAndVerifyCQLData(ctx, sourceHosts)
		defer di.Close()

		framework.By("Scheduling a backup for source ScyllaCluster")
		sourceSCCopy := sourceSC.DeepCopy()
		sourceSCCopy.Spec.Backups = append(sourceSCCopy.Spec.Backups, scyllav1.BackupTaskSpec{
			TaskSpec: scyllav1.TaskSpec{
				SchedulerTaskSpec: scyllav1.SchedulerTaskSpec{
					NumRetries: pointer.Ptr[int64](utils.ScyllaDBManagerTaskNumRetries),
					RetryWait: &metav1.Duration{
						Duration: utils.ScyllaDBManagerTaskRetryWait,
					},
				},
				Name: "backup",
			},
			Location:  []string{objectStorageLocation},
			Retention: 1,
		})

		patchData, err := controllerhelpers.GenerateMergePatch(sourceSC, sourceSCCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sourceSC, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, sourceSC.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sourceSC.Spec.Repairs).To(o.BeEmpty())
		o.Expect(sourceSC.Spec.Backups).To(o.HaveLen(1))
		o.Expect(sourceSC.Spec.Backups[0].Name).To(o.Equal("backup"))
		o.Expect(sourceSC.Spec.Backups[0].Location).To(o.Equal([]string{objectStorageLocation}))
		o.Expect(sourceSC.Spec.Backups[0].Retention).To(o.Equal(int64(1)))

		framework.By("Waiting for source ScyllaCluster to sync backups with Scylla Manager")
		backupTaskScheduledCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, b := range cluster.Status.Backups {
				if b.Name == sourceSC.Spec.Backups[0].Name {
					if b.ID == nil || len(*b.ID) == 0 {
						return false, nil
					}

					if b.Error != nil {
						return false, errors.New(*b.Error)
					}

					return true, nil
				}
			}

			return false, nil
		}

		taskSchedulingCtx, taskSchedulingCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("backup task %q has not been scheduled in ScyllaDB Manager in time", sourceSC.Spec.Backups[0].Name),
		)
		defer taskSchedulingCtxCancel()

		sourceSC, err = controllerhelpers.WaitForScyllaClusterState(taskSchedulingCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sourceSC.Namespace), sourceSC.Name, controllerhelpers.WaitForStateOptions{}, backupTaskScheduledCond)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sourceSC.Status.Repairs).To(o.BeEmpty())
		o.Expect(sourceSC.Status.Backups).To(o.HaveLen(1))
		o.Expect(sourceSC.Status.Backups[0].Name).To(o.Equal(sourceSC.Spec.Backups[0].Name))
		o.Expect(sourceSC.Status.Backups[0].Location).To(o.Equal(sourceSC.Spec.Backups[0].Location))
		o.Expect(sourceSC.Status.Backups[0].Retention).NotTo(o.BeNil())
		o.Expect(*sourceSC.Status.Backups[0].Retention).To(o.Equal(sourceSC.Spec.Backups[0].Retention))

		managerClient, err := utils.GetManagerClient(ctx, f.KubeAdminClient().CoreV1(), framework.TestContext.ScyllaDBManagerNamespace)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying that backup task properties were synchronized")
		tasks, err := managerClient.ListTasks(ctx, *sourceSC.Status.ManagerID, managerclient.BackupTask, false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(tasks.TaskListItemSlice).To(o.HaveLen(1))
		backupTask := tasks.TaskListItemSlice[0]
		o.Expect(backupTask.Name).To(o.Equal(sourceSC.Status.Backups[0].Name))
		o.Expect(backupTask.ID).To(o.Equal(*sourceSC.Status.Backups[0].ID))
		o.Expect(backupTask.Properties.(map[string]interface{})["location"]).To(o.ConsistOf(sourceSC.Status.Backups[0].Location))
		o.Expect(backupTask.Properties.(map[string]interface{})["retention"].(json.Number).Int64()).To(o.Equal(*sourceSC.Status.Backups[0].Retention))

		// Sanity check to avoid panics.
		o.Expect(sourceSC.Status.ManagerID).NotTo(o.BeNil())
		sourceManagerClusterID := *sourceSC.Status.ManagerID
		o.Expect(sourceManagerClusterID).NotTo(o.BeEmpty())

		framework.By("Waiting for the backup task to finish")
		backupTaskCompletionCtx, backupTaskCompletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskCompletionTimeout,
			fmt.Errorf("backup task %q has not completed in time", backupTask.ID),
		)
		defer backupTaskCompletionCtxCancel()

		o.Eventually(verification.VerifyScyllaDBManagerBackupTaskCompleted).
			WithContext(backupTaskCompletionCtx).
			WithPolling(5*time.Second).
			WithArguments(managerClient, sourceManagerClusterID, backupTask.ID).
			Should(o.Succeed())

		backupProgress, err := managerClient.BackupProgress(ctx, sourceManagerClusterID, backupTask.ID, "latest")
		o.Expect(err).NotTo(o.HaveOccurred())
		snapshotTag := backupProgress.Progress.SnapshotTag
		o.Expect(snapshotTag).NotTo(o.BeEmpty())

		framework.By("Deleting the backup task for source ScyllaCluster")
		sourceSC, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(
			ctx,
			sourceSC.Name,
			types.JSONPatchType,
			[]byte(`[{"op":"remove","path":"/spec/backups/0"}]`),
			metav1.PatchOptions{},
		)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sourceSC.Spec.Backups).To(o.BeEmpty())

		framework.By("Waiting for source ScyllaCluster to sync backup task deletion with Scylla Manager")
		backupTaskDeletedCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			return len(cluster.Status.Backups) == 0, nil
		}

		taskDeletionCtx, taskDeletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("backup task deletion has not been reconciled in time"),
		)
		defer taskDeletionCtxCancel()

		sourceSC, err = controllerhelpers.WaitForScyllaClusterState(taskDeletionCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sourceSC.Namespace), sourceSC.Name, controllerhelpers.WaitForStateOptions{}, backupTaskDeletedCond)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying that backup task deletion was synchronized")
		// Progressing conditions of the underlying ScyllaDBManagerTasks are not propagated to ScyllaClusters by the migration controller,
		// neither does the controller await the deletion of ScyllaDBManagerTasks.
		// Task deletion from ScyllaDB Manager state is asynchronous to ScyllaCluster state update.
		backupTaskDeletionCtx, backupTaskDeletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("backup task has not been deleted from ScyllaDB Manager state in time"),
		)
		defer backupTaskDeletionCtxCancel()

		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			tasks, err = managerClient.ListTasks(ctx, sourceManagerClusterID, "backup", false, "", "")
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(tasks.TaskListItemSlice).To(o.BeEmpty())
		}).
			WithContext(backupTaskDeletionCtx).
			WithPolling(5 * time.Second).
			Should(o.Succeed())

		// Close the existing session to avoid polluting the logs.
		di.Close()

		framework.By("Deleting source ScyllaCluster")
		var propagationPolicy = metav1.DeletePropagationForeground
		err = f.ScyllaClient().ScyllaV1().ScyllaClusters(sourceSC.Namespace).Delete(ctx, sourceSC.Name, metav1.DeleteOptions{
			Preconditions: &metav1.Preconditions{
				UID: &sourceSC.UID,
			},
			PropagationPolicy: &propagationPolicy,
		})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for source ScyllaCluster to be deleted")
		sourceScyllaClusterDeletionCtx, sourceScyllaClusterDeletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBTerminationTimeout,
			fmt.Errorf("ScyllaCluster %q has not been deleted in time", naming.ObjRef(sourceSC)),
		)

		defer sourceScyllaClusterDeletionCtxCancel()
		err = framework.WaitForObjectDeletion(
			sourceScyllaClusterDeletionCtx,
			f.DynamicClient(),
			scyllav1.GroupVersion.WithResource("scyllaclusters"),
			sourceSC.Namespace,
			sourceSC.Name,
			&sourceSC.UID,
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		targetSC := f.GetDefaultScyllaCluster()
		targetSC.Spec.Datacenter.Racks[0].Members = sourceSC.Spec.Datacenter.Racks[0].Members
		targetSC.Spec.Repository = sourceSC.Spec.Repository
		targetSC.Spec.Version = sourceSC.Spec.Version

		setUpObjectStorageCredentials(ctx, f.Namespace(), f.Client, targetSC, objectStorageSettings)

		framework.By("Creating target ScyllaCluster")
		targetSC, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Create(ctx, targetSC, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for target ScyllaCluster to roll out (RV=%s)", targetSC.ResourceVersion)
		targetScyllaClusterRolloutCtx, targetScyllaClusterRolloutCtxCancel := utils.ContextForRollout(ctx, targetSC)
		defer targetScyllaClusterRolloutCtxCancel()
		targetSC, err = controllerhelpers.WaitForScyllaClusterState(targetScyllaClusterRolloutCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(targetSC.Namespace), targetSC.Name, controllerhelpers.WaitForStateOptions{}, utils.IsScyllaClusterRolledOut)
		o.Expect(err).NotTo(o.HaveOccurred())

		scyllaclusterverification.Verify(ctx, f.KubeClient(), f.ScyllaClient(), targetSC)
		scyllaclusterverification.WaitForFullQuorum(ctx, f.KubeClient().CoreV1(), targetSC)

		framework.By("Verifying that target cluster is missing the source cluster data")
		targetHosts, err := utils.GetBroadcastRPCAddresses(ctx, f.KubeClient().CoreV1(), targetSC)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(targetHosts).To(o.HaveLen(int(utils.GetMemberCount(targetSC))))
		err = di.SetClientEndpoints(targetHosts)
		o.Expect(err).NotTo(o.HaveOccurred())
		err = di.AwaitSchemaAgreement(ctx)
		o.Expect(err).NotTo(o.HaveOccurred())
		_, err = di.Read()
		o.Expect(err).To(o.HaveOccurred())
		o.Expect(err).To(o.MatchError(o.And(o.ContainSubstring("Keyspace"), o.ContainSubstring("does not exist"))))

		// Close the existing session to avoid polluting the logs.
		di.Close()

		framework.By("Waiting for ScyllaDB Manager cluster ID to propagate to target ScyllaCluster's status")
		targetRegistrationCtx, targetRegistrationCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerClusterSyncTimeout,
			fmt.Errorf("ScyllaCluster %q has not registered with global ScyllaDB Manager instance in time", naming.ObjRef(targetSC)),
		)
		defer targetRegistrationCtxCancel()

		targetSC, err = controllerhelpers.WaitForScyllaClusterState(
			targetRegistrationCtx,
			f.ScyllaClient().ScyllaV1().ScyllaClusters(targetSC.Namespace),
			targetSC.Name,
			controllerhelpers.WaitForStateOptions{},
			utils.IsScyllaClusterRegisteredWithManager,
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		// Assert presence of target SC's manager ID before using it to register a restore task.
		o.Expect(targetSC.Status.ManagerID).NotTo(o.BeNil())
		targetManagerClusterID := *targetSC.Status.ManagerID
		o.Expect(targetManagerClusterID).NotTo(o.BeEmpty())

		scyllaManagerPods, err := f.KubeAdminClient().CoreV1().Pods(framework.TestContext.ScyllaDBManagerNamespace).List(ctx, metav1.ListOptions{
			LabelSelector: naming.ManagerSelector().String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(scyllaManagerPods.Items).NotTo(o.BeEmpty())

		scyllaManagerPod := scyllaManagerPods.Items[0]

		framework.By("Creating a schema restore task")
		stdout, stderr, err := utils.ExecWithOptions(ctx, f.AdminClientConfig(), f.KubeAdminClient().CoreV1(), utils.ExecOptions{
			Command: []string{
				"sctool",
				"restore",
				fmt.Sprintf("--cluster=%s", targetManagerClusterID),
				fmt.Sprintf("--location=%s", objectStorageLocation),
				fmt.Sprintf("--snapshot-tag=%s", snapshotTag),
				"--restore-schema",
				fmt.Sprintf("--num-retries=%d", utils.ScyllaDBManagerTaskNumRetries),
				fmt.Sprintf("--retry-wait=%s", utils.ScyllaDBManagerTaskRetryWait),
			},
			Namespace:     scyllaManagerPod.Namespace,
			PodName:       scyllaManagerPod.Name,
			ContainerName: "scylla-manager",
			CaptureStdout: true,
			CaptureStderr: true,
		})
		o.Expect(err).NotTo(o.HaveOccurred(), stdout, stderr)

		_, schemaRestoreTaskID, err := managerClient.TaskSplit(ctx, targetManagerClusterID, strings.TrimSpace(stdout))
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for schema restore to finish")
		schemaRestoreTaskCompletionCtx, schemaRestoreTaskCompletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskCompletionTimeout,
			fmt.Errorf("schema restore task %q has not completed in time", schemaRestoreTaskID),
		)
		defer schemaRestoreTaskCompletionCtxCancel()

		o.Eventually(verification.VerifyScyllaDBManagerRestoreTaskCompleted).
			WithContext(schemaRestoreTaskCompletionCtx).
			WithPolling(5*time.Second).
			WithArguments(managerClient, targetManagerClusterID, schemaRestoreTaskID.String()).
			Should(o.Succeed())

		framework.By("Creating a tables restore task")
		stdout, stderr, err = utils.ExecWithOptions(ctx, f.AdminClientConfig(), f.KubeAdminClient().CoreV1(), utils.ExecOptions{
			Command: []string{
				"sctool",
				"restore",
				fmt.Sprintf("--cluster=%s", targetManagerClusterID),
				fmt.Sprintf("--location=%s", objectStorageLocation),
				fmt.Sprintf("--snapshot-tag=%s", snapshotTag),
				"--restore-tables",
				fmt.Sprintf("--num-retries=%d", utils.ScyllaDBManagerTaskNumRetries),
				fmt.Sprintf("--retry-wait=%s", utils.ScyllaDBManagerTaskRetryWait),
			},
			Namespace:     scyllaManagerPod.Namespace,
			PodName:       scyllaManagerPod.Name,
			ContainerName: "scylla-manager",
			CaptureStdout: true,
			CaptureStderr: true,
		})
		o.Expect(err).NotTo(o.HaveOccurred(), stdout, stderr)

		_, tablesRestoreTaskID, err := managerClient.TaskSplit(ctx, targetManagerClusterID, strings.TrimSpace(stdout))
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for tables restore to finish")
		tablesRestoreTaskCompletionCtx, tablesRestoreTaskCompletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskCompletionTimeout,
			fmt.Errorf("tables restore task %q has not completed in time", tablesRestoreTaskID),
		)
		defer tablesRestoreTaskCompletionCtxCancel()

		o.Eventually(verification.VerifyScyllaDBManagerRestoreTaskCompleted).
			WithContext(tablesRestoreTaskCompletionCtx).
			WithPolling(5*time.Second).
			WithArguments(managerClient, targetManagerClusterID, tablesRestoreTaskID.String()).
			Should(o.Succeed())

		framework.By("Validating that the data restored from source cluster backup is available in target cluster")
		targetHosts, err = utils.GetBroadcastRPCAddresses(ctx, f.KubeClient().CoreV1(), targetSC)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(targetHosts).To(o.HaveLen(int(utils.GetMemberCount(targetSC))))
		err = di.SetClientEndpoints(targetHosts)
		o.Expect(err).NotTo(o.HaveOccurred())

		verification.VerifyCQLData(ctx, di)
	})

	g.It("should back up the schema of a cluster with authentication using CQL credentials and a client certificate", func(ctx g.SpecContext) {
		const (
			managerRoleName = "scylla_manager"
			keyspaceName    = "manager_cql_credentials"
		)

		cm, _, err := scyllafixture.ScyllaDBConfigTemplate.RenderObject(map[string]any{
			"config": strings.TrimPrefix(fmt.Sprintf(`
authenticator: PasswordAuthenticator
authorizer: CassandraAuthorizer
auth_superuser_name: %s
auth_superuser_salted_password: '%s'
`, cqlAlternatorUser, cqlAlternatorPasswordSaltedHash), "\n"),
		})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Creating a ScyllaDB config ConfigMap enabling AuthN+AuthZ")
		cm, err = f.KubeClient().CoreV1().ConfigMaps(f.Namespace()).Create(ctx, cm, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		sc := f.GetDefaultScyllaCluster()
		sc.Spec.Datacenter.Racks[0].Members = 1
		sc.Spec.Datacenter.Racks[0].ScyllaConfig = cm.Name

		objectStorageSettings, ok := f.GetClusterObjectStorageSettings()
		o.Expect(ok).To(o.BeTrue(), "cluster object storage settings must be configured for this test")

		setUpObjectStorageCredentials(ctx, f.Namespace(), f.Client, sc, objectStorageSettings)

		objectStorageLocation := utils.LocationForScyllaManager(objectStorageSettings)

		framework.By("Creating a ScyllaCluster with authentication")
		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Create(ctx, sc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for the ScyllaCluster to roll out (RV=%s)", sc.ResourceVersion)
		rolloutCtx, rolloutCtxCancel := utils.ContextForRollout(ctx, sc)
		defer rolloutCtxCancel()
		sc, err = controllerhelpers.WaitForScyllaClusterState(rolloutCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace), sc.Name, controllerhelpers.WaitForStateOptions{}, utils.IsScyllaClusterRolledOut, utils.IsScyllaClusterRegisteredWithManager)
		o.Expect(err).NotTo(o.HaveOccurred())

		scyllaclusterverification.Verify(ctx, f.KubeClient(), f.ScyllaClient(), sc)
		scyllaclusterverification.WaitForFullQuorum(ctx, f.KubeClient().CoreV1(), sc)

		managerClusterID := *sc.Status.ManagerID

		svcIP, err := utils.GetIdentityServiceIP(ctx, f.KubeClient().CoreV1(), sc)
		o.Expect(err).NotTo(o.HaveOccurred())

		cqlConfig := gocql.NewCluster(svcIP)
		cqlConfig.Authenticator = gocql.PasswordAuthenticator{
			Username: cqlAlternatorUser,
			Password: cqlAlternatorPassword,
		}
		cqlConfig.Consistency = gocql.All
		cqlSession, err := cqlConfig.CreateSession()
		o.Expect(err).NotTo(o.HaveOccurred())
		defer cqlSession.Close()

		framework.By("Creating a keyspace to back up")
		err = cqlSession.Query(fmt.Sprintf(`CREATE KEYSPACE %s WITH replication = {'class': 'NetworkTopologyStrategy'}`, keyspaceName)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())
		err = cqlSession.Query(fmt.Sprintf(`CREATE TABLE %s.test (id int PRIMARY KEY, data text)`, keyspaceName)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Scheduling a backup for the ScyllaCluster")
		scCopy := sc.DeepCopy()
		scCopy.Spec.Backups = append(scCopy.Spec.Backups, scyllav1.BackupTaskSpec{
			TaskSpec: scyllav1.TaskSpec{
				SchedulerTaskSpec: scyllav1.SchedulerTaskSpec{
					// A retry would race the manual runs this test starts, so every run is started explicitly.
					NumRetries: pointer.Ptr[int64](0),
				},
				Name: "backup",
			},
			Location:  []string{objectStorageLocation},
			Retention: 3,
		})

		patchData, err := controllerhelpers.GenerateMergePatch(sc, scCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, sc.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		taskSchedulingCtx, taskSchedulingCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("backup task %q has not been scheduled in ScyllaDB Manager in time", sc.Spec.Backups[0].Name),
		)
		defer taskSchedulingCtxCancel()

		sc, err = controllerhelpers.WaitForScyllaClusterState(taskSchedulingCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace), sc.Name, controllerhelpers.WaitForStateOptions{}, func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, b := range cluster.Status.Backups {
				if b.Name != sc.Spec.Backups[0].Name {
					continue
				}

				if b.Error != nil {
					return false, errors.New(*b.Error)
				}

				return b.ID != nil && len(*b.ID) != 0, nil
			}

			return false, nil
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sc.Status.Backups).To(o.HaveLen(1))
		backupTaskID := *sc.Status.Backups[0].ID

		managerClient, err := utils.GetManagerClient(ctx, f.KubeAdminClient().CoreV1())
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for the backup to fail without CQL credentials")
		backupTaskFailureCtx, backupTaskFailureCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskCompletionTimeout,
			fmt.Errorf("backup task %q has not failed in time", backupTaskID),
		)
		defer backupTaskFailureCtxCancel()

		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			backupProgress, err := managerClient.BackupProgress(ctx, managerClusterID, backupTaskID, "latest")
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(backupProgress.Run).NotTo(o.BeNil())
			eo.Expect(backupProgress.Run.Status).To(o.Equal(managerclient.TaskStatusError))
			eo.Expect(backupProgress.Run.Cause).To(o.ContainSubstring("CQL credentials are required"))
		}).
			WithContext(backupTaskFailureCtx).
			WithPolling(5 * time.Second).
			Should(o.Succeed())

		framework.By("Creating a CQL role for ScyllaDB Manager")
		managerRolePassword := apimachineryutilrand.String(32)
		err = cqlSession.Query(fmt.Sprintf(`CREATE ROLE %s WITH PASSWORD = '%s' AND LOGIN = true`, managerRoleName, managerRolePassword)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())

		err = cqlSession.Query(fmt.Sprintf(`GRANT CREATE ON ALL KEYSPACES TO %s`, managerRoleName)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())

		credentialsSecret, err := f.KubeClient().CoreV1().Secrets(f.Namespace()).Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "scylladb-manager-cql-credentials-",
			},
			Data: map[string][]byte{
				"username": []byte(managerRoleName),
				"password": []byte(managerRolePassword),
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Setting CQL credentials and a client certificate for ScyllaDB Manager")
		scCopy = sc.DeepCopy()
		scCopy.Spec.ScyllaDBManager = &scyllav1.ScyllaDBManagerOptions{
			CQL: &scyllav1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef: &scyllav1.LocalObjectReference{
					Name: credentialsSecret.Name,
				},
				ClientTLSKeyPairSecretRef: &scyllav1.LocalObjectReference{
					Name: naming.GetScyllaClusterLocalUserAdminCertName(sc.Name),
				},
			},
		}

		patchData, err = controllerhelpers.GenerateMergePatch(sc, scCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, sc.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for ScyllaDB Manager to receive the CQL credentials")
		var managedHash string
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			// Getting a single cluster omits the credentials, and listing reports them only as set, never their values.
			managerClusters, err := managerClient.ListClusters(ctx)
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(managerClusters).To(o.ContainElement(o.And(
				o.HaveField("ID", managerClusterID),
				o.HaveField("Username", o.Not(o.BeEmpty())),
				o.HaveField("Password", o.Not(o.BeEmpty())),
				o.HaveField("ForceTLSDisabled", o.BeFalse()),
				o.HaveField("ForceNonSslSessionPort", o.BeFalse()),
			)))

			managerCluster, err := managerClient.GetCluster(ctx, managerClusterID)
			eo.Expect(err).NotTo(o.HaveOccurred())
			managedHash = managerCluster.Labels[naming.ManagedHash]
		}).
			WithContext(ctx).
			WithTimeout(utils.ScyllaDBManagerTaskSyncTimeout).
			WithPolling(5 * time.Second).
			Should(o.Succeed())

		runBackupWithSchema := func(previousSnapshotTag string) string {
			g.GinkgoHelper()

			err := managerClient.StartTask(ctx, managerClusterID, managerclient.BackupTask, uuid.MustParse(backupTaskID), false)
			o.Expect(err).NotTo(o.HaveOccurred())

			backupTaskCompletionCtx, backupTaskCompletionCtxCancel := context.WithTimeoutCause(
				ctx,
				utils.ScyllaDBManagerTaskCompletionTimeout,
				fmt.Errorf("backup task %q has not completed in time", backupTaskID),
			)
			defer backupTaskCompletionCtxCancel()

			var snapshotTag string
			o.Eventually(func(eo o.Gomega, ctx context.Context) {
				verification.VerifyScyllaDBManagerBackupTaskCompleted(eo, ctx, managerClient, managerClusterID, backupTaskID)

				backupProgress, err := managerClient.BackupProgress(ctx, managerClusterID, backupTaskID, "latest")
				eo.Expect(err).NotTo(o.HaveOccurred())
				snapshotTag = backupProgress.Progress.SnapshotTag
				eo.Expect(snapshotTag).NotTo(o.Equal(previousSnapshotTag))
			}).
				WithContext(backupTaskCompletionCtx).
				WithPolling(5 * time.Second).
				Should(o.Succeed())

			backupSchema, err := managerClient.BackupDescribeSchema(ctx, managerClusterID, snapshotTag, objectStorageLocation, "", "")
			o.Expect(err).NotTo(o.HaveOccurred())
			o.Expect(backupSchema.Schema).To(o.ContainElement(o.HaveField("Keyspace", keyspaceName)))

			return snapshotTag
		}

		framework.By("Running a backup with the schema")
		snapshotTag := runBackupWithSchema("")

		framework.By("Rotating the password of the ScyllaDB Manager CQL role")
		managerRolePassword = apimachineryutilrand.String(32)
		err = cqlSession.Query(fmt.Sprintf(`ALTER ROLE %s WITH PASSWORD = '%s'`, managerRoleName, managerRolePassword)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())

		credentialsSecretCopy := credentialsSecret.DeepCopy()
		credentialsSecretCopy.Data["password"] = []byte(managerRolePassword)
		_, err = f.KubeClient().CoreV1().Secrets(f.Namespace()).Update(ctx, credentialsSecretCopy, metav1.UpdateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for ScyllaDB Manager to receive the rotated CQL credentials")
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			managerCluster, err := managerClient.GetCluster(ctx, managerClusterID)
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(managerCluster.Labels[naming.ManagedHash]).NotTo(o.Equal(managedHash))
		}).
			WithContext(ctx).
			WithTimeout(utils.ScyllaDBManagerTaskSyncTimeout).
			WithPolling(5 * time.Second).
			Should(o.Succeed())

		framework.By("Running a backup with the schema after the rotation")
		snapshotTag = runBackupWithSchema(snapshotTag)

		framework.By("Dropping the backed up keyspace")
		// ScyllaDB Manager refuses to restore the schema over a keyspace that already exists.
		err = cqlSession.Query(fmt.Sprintf(`DROP KEYSPACE %s`, keyspaceName)).WithContext(ctx).Exec()
		o.Expect(err).NotTo(o.HaveOccurred())

		scyllaManagerPods, err := f.KubeAdminClient().CoreV1().Pods(naming.ScyllaManagerNamespace).List(ctx, metav1.ListOptions{
			LabelSelector: naming.ManagerSelector().String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(scyllaManagerPods.Items).NotTo(o.BeEmpty())

		scyllaManagerPod := scyllaManagerPods.Items[0]

		framework.By("Creating a schema restore task")
		stdout, stderr, err := utils.ExecWithOptions(ctx, f.AdminClientConfig(), f.KubeAdminClient().CoreV1(), utils.ExecOptions{
			Command: []string{
				"sctool",
				"restore",
				fmt.Sprintf("--cluster=%s", managerClusterID),
				fmt.Sprintf("--location=%s", objectStorageLocation),
				fmt.Sprintf("--snapshot-tag=%s", snapshotTag),
				"--restore-schema",
				fmt.Sprintf("--num-retries=%d", utils.ScyllaDBManagerTaskNumRetries),
				fmt.Sprintf("--retry-wait=%s", utils.ScyllaDBManagerTaskRetryWait),
			},
			Namespace:     scyllaManagerPod.Namespace,
			PodName:       scyllaManagerPod.Name,
			ContainerName: "scylla-manager",
			CaptureStdout: true,
			CaptureStderr: true,
		})
		o.Expect(err).NotTo(o.HaveOccurred(), stdout, stderr)

		_, schemaRestoreTaskID, err := managerClient.TaskSplit(ctx, managerClusterID, strings.TrimSpace(stdout))
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for schema restore to finish")
		schemaRestoreTaskCompletionCtx, schemaRestoreTaskCompletionCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskCompletionTimeout,
			fmt.Errorf("schema restore task %q has not completed in time", schemaRestoreTaskID),
		)
		defer schemaRestoreTaskCompletionCtxCancel()

		o.Eventually(verification.VerifyScyllaDBManagerRestoreTaskCompleted).
			WithContext(schemaRestoreTaskCompletionCtx).
			WithPolling(5*time.Second).
			WithArguments(managerClient, managerClusterID, schemaRestoreTaskID.String()).
			Should(o.Succeed())

		framework.By("Verifying that the schema restore recreated the keyspace")
		var restoredTableName string
		err = cqlSession.Query(`SELECT table_name FROM system_schema.tables WHERE keyspace_name = ?`, keyspaceName).WithContext(ctx).Scan(&restoredTableName)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(restoredTableName).To(o.Equal("test"))
	})

	g.It("should discover cluster and sync errors for invalid tasks and invalid updates to existing tasks", func(ctx g.SpecContext) {
		sc := f.GetDefaultScyllaCluster()
		sc.Spec.Datacenter.Racks[0].Members = 1

		objectStorageSettings, ok := f.GetClusterObjectStorageSettings()
		o.Expect(ok).To(o.BeTrue(), "cluster object storage settings must be configured for this test")

		setUpObjectStorageCredentials(ctx, f.Namespace(), f.Client, sc, objectStorageSettings)

		validObjectStorageLocation := utils.LocationForScyllaManager(objectStorageSettings)

		framework.By("Creating a ScyllaCluster")
		sc, err := f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Create(ctx, sc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for the ScyllaCluster to roll out (RV=%s)", sc.ResourceVersion)
		rolloutCtx, rolloutCtxCancel := utils.ContextForRollout(ctx, sc)
		defer rolloutCtxCancel()
		sc, err = controllerhelpers.WaitForScyllaClusterState(rolloutCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace), sc.Name, controllerhelpers.WaitForStateOptions{}, utils.IsScyllaClusterRolledOut)
		o.Expect(err).NotTo(o.HaveOccurred())

		scyllaclusterverification.Verify(ctx, f.KubeClient(), f.ScyllaClient(), sc)
		scyllaclusterverification.WaitForFullQuorum(ctx, f.KubeClient().CoreV1(), sc)

		hosts, err := utils.GetBroadcastRPCAddresses(ctx, f.KubeClient().CoreV1(), sc)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(hosts).To(o.HaveLen(1))
		di := verification.InsertAndVerifyCQLData(ctx, hosts)
		defer di.Close()

		// We get the ScyllaDB Manager cluster ID from the ScyllaCluster's status explicitly as the tasks may report errors without the cluster being registered with ScyllaDB Manager first.
		framework.By("Waiting for ScyllaDB Manager cluster ID to propagate to ScyllaCluster's status")
		registrationCtx, registrationCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerClusterSyncTimeout,
			fmt.Errorf("ScyllaCluster %q has not registered with global ScyllaDB Manager instance in time", naming.ObjRef(sc)),
		)
		defer registrationCtxCancel()

		sc, err = controllerhelpers.WaitForScyllaClusterState(registrationCtx, f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace), sc.Name, controllerhelpers.WaitForStateOptions{}, utils.IsScyllaClusterRegisteredWithManager)
		o.Expect(err).NotTo(o.HaveOccurred())

		o.Expect(sc.Status.ManagerID).NotTo(o.BeNil())
		managerClusterID := *sc.Status.ManagerID
		o.Expect(managerClusterID).NotTo(o.BeEmpty())

		framework.By("Scheduling invalid tasks for ScyllaCluster")
		scCopy := sc.DeepCopy()
		scCopy.Spec.Backups = append(scCopy.Spec.Backups, scyllav1.BackupTaskSpec{
			TaskSpec: scyllav1.TaskSpec{
				Name: "backup",
			},
			Location: []string{"invalid:invalid"},
		})
		scCopy.Spec.Repairs = append(scCopy.Spec.Repairs, scyllav1.RepairTaskSpec{
			TaskSpec: scyllav1.TaskSpec{
				Name: "repair",
			},
			Host: pointer.Ptr("invalid"),
		})

		patchData, err := controllerhelpers.GenerateMergePatch(sc, scCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, sc.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sc.Spec.Backups).To(o.HaveLen(1))
		o.Expect(sc.Spec.Backups[0].Name).To(o.Equal("backup"))
		o.Expect(sc.Spec.Backups[0].Location).To(o.Equal([]string{"invalid:invalid"}))
		o.Expect(sc.Spec.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Spec.Repairs[0].Name).To(o.Equal("repair"))
		o.Expect(sc.Spec.Repairs[0].Host).To(o.Equal(pointer.Ptr("invalid")))

		framework.By("Waiting for ScyllaCluster to sync task errors with Scylla Manager")
		backupTaskFailedCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, b := range cluster.Status.Backups {
				if b.Name == sc.Spec.Backups[0].Name {
					return b.Error != nil && len(*b.Error) != 0, nil
				}
			}

			return false, nil
		}
		repairTaskFailedCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, r := range cluster.Status.Repairs {
				if r.Name == sc.Spec.Repairs[0].Name {
					return r.Error != nil && len(*r.Error) != 0, nil
				}
			}

			return false, nil
		}

		taskErrorSyncCtx, taskErrorSyncCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("task errors have not been propagated to ScyllaCluster %q status in time", naming.ObjRef(sc)),
		)
		defer taskErrorSyncCtxCancel()

		sc, err = controllerhelpers.WaitForScyllaClusterState(
			taskErrorSyncCtx,
			f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace),
			sc.Name,
			controllerhelpers.WaitForStateOptions{},
			repairTaskFailedCond,
			backupTaskFailedCond,
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying that only task names and errors were propagated to status")
		o.Expect(sc.Status.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Status.Repairs[0].Name).To(o.Equal(sc.Spec.Repairs[0].Name))
		o.Expect(sc.Status.Repairs[0].Error).NotTo(o.BeNil())
		o.Expect(sc.Status.Repairs[0].Host).To(o.BeNil())
		o.Expect(sc.Status.Backups).To(o.HaveLen(1))
		o.Expect(sc.Status.Backups[0].Name).To(o.Equal(sc.Spec.Backups[0].Name))
		o.Expect(sc.Status.Backups[0].Error).NotTo(o.BeNil())
		o.Expect(sc.Status.Backups[0].Location).To(o.BeNil())

		managerClient, err := utils.GetManagerClient(ctx, f.KubeAdminClient().CoreV1(), framework.TestContext.ScyllaDBManagerNamespace)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying that tasks are not in manager state")
		repairTasks, err := managerClient.ListTasks(ctx, managerClusterID, "repair", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(repairTasks.TaskListItemSlice).To(o.BeEmpty())
		backupTasks, err := managerClient.ListTasks(ctx, managerClusterID, "backup", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(backupTasks.TaskListItemSlice).To(o.BeEmpty())

		framework.By("Scheduling valid backup and repair tasks")
		scCopy = sc.DeepCopy()
		scCopy.Spec.Backups = []scyllav1.BackupTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					SchedulerTaskSpec: scyllav1.SchedulerTaskSpec{
						NumRetries: pointer.Ptr[int64](utils.ScyllaDBManagerTaskNumRetries),
						RetryWait: &metav1.Duration{
							Duration: utils.ScyllaDBManagerTaskRetryWait,
						},
					},
					Name: "backup",
				},
				Location: []string{validObjectStorageLocation},
			},
		}
		scCopy.Spec.Repairs = []scyllav1.RepairTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					SchedulerTaskSpec: scyllav1.SchedulerTaskSpec{
						NumRetries: pointer.Ptr[int64](utils.ScyllaDBManagerTaskNumRetries),
						RetryWait: &metav1.Duration{
							Duration: utils.ScyllaDBManagerTaskRetryWait,
						},
					},
					Name: "repair",
				},
			},
		}

		patchData, err = controllerhelpers.GenerateMergePatch(sc, scCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, scCopy.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sc.Spec.Backups).To(o.HaveLen(1))
		o.Expect(sc.Spec.Backups[0].Name).To(o.Equal("backup"))
		o.Expect(sc.Spec.Backups[0].Location).To(o.Equal([]string{validObjectStorageLocation}))
		o.Expect(sc.Spec.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Spec.Repairs[0].Name).To(o.Equal("repair"))
		o.Expect(sc.Spec.Repairs[0].Host).To(o.BeNil())

		framework.By("Waiting for ScyllaCluster to sync valid tasks with Scylla Manager")
		backupTaskScheduledCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, b := range cluster.Status.Backups {
				if b.Name == sc.Spec.Backups[0].Name {
					if b.ID == nil || len(*b.ID) == 0 {
						return false, nil
					}

					if b.Error != nil {
						return false, nil
					}

					return true, nil
				}
			}
			return false, nil
		}
		repairTaskScheduledCond := func(cluster *scyllav1.ScyllaCluster) (bool, error) {
			for _, r := range cluster.Status.Repairs {
				if r.Name == sc.Spec.Repairs[0].Name {
					if r.ID == nil || len(*r.ID) == 0 {
						return false, nil
					}

					if r.Error != nil {
						return false, nil
					}

					return true, nil
				}
			}
			return false, nil
		}

		taskSchedulingCtx, taskSchedulingCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("valid tasks for ScyllaCluster %q have not been scheduled with ScyllaDB Manager in time", naming.ObjRef(sc)),
		)
		defer taskSchedulingCtxCancel()

		sc, err = controllerhelpers.WaitForScyllaClusterState(
			taskSchedulingCtx,
			f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace),
			sc.Name,
			controllerhelpers.WaitForStateOptions{},
			backupTaskScheduledCond,
			repairTaskScheduledCond,
		)
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sc.Status.Backups).To(o.HaveLen(1))
		o.Expect(sc.Status.Backups[0].ID).NotTo(o.BeNil())
		o.Expect(sc.Status.Backups[0].Name).To(o.Equal(sc.Spec.Backups[0].Name))
		o.Expect(sc.Status.Backups[0].Error).To(o.BeNil())
		o.Expect(sc.Status.Backups[0].Location).To(o.Equal(sc.Spec.Backups[0].Location))
		o.Expect(sc.Status.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Status.Repairs[0].ID).NotTo(o.BeNil())
		o.Expect(sc.Status.Repairs[0].Name).To(o.Equal(sc.Spec.Repairs[0].Name))
		o.Expect(sc.Status.Repairs[0].Error).To(o.BeNil())
		o.Expect(sc.Status.Repairs[0].Host).To(o.BeNil())

		framework.By("Verifying that valid task statuses were synchronized")
		backupTasks, err = managerClient.ListTasks(ctx, managerClusterID, "backup", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(backupTasks.TaskListItemSlice).To(o.HaveLen(1))
		backupTask := backupTasks.TaskListItemSlice[0]
		o.Expect(backupTask.Name).To(o.Equal(sc.Status.Backups[0].Name))
		o.Expect(backupTask.ID).To(o.Equal(*sc.Status.Backups[0].ID))

		repairTasks, err = managerClient.ListTasks(ctx, managerClusterID, "repair", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(repairTasks.TaskListItemSlice).To(o.HaveLen(1))
		repairTask := repairTasks.TaskListItemSlice[0]
		o.Expect(repairTask.Name).To(o.Equal(sc.Status.Repairs[0].Name))
		o.Expect(repairTask.ID).To(o.Equal(*sc.Status.Repairs[0].ID))

		framework.By("Updating the tasks with invalid properties")
		scCopy = sc.DeepCopy()
		scCopy.Spec.Backups = []scyllav1.BackupTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					Name: "backup",
				},
				Location: []string{"invalid:invalid"},
			},
		}
		scCopy.Spec.Repairs = []scyllav1.RepairTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					Name: "repair",
				},
				Host: pointer.Ptr("invalid"),
			},
		}

		patchData, err = controllerhelpers.GenerateMergePatch(sc, scCopy)
		o.Expect(err).NotTo(o.HaveOccurred())

		sc, err = f.ScyllaClient().ScyllaV1().ScyllaClusters(f.Namespace()).Patch(ctx, sc.Name, types.MergePatchType, patchData, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(sc.Spec.Backups).To(o.HaveLen(1))
		o.Expect(sc.Spec.Backups[0].Name).To(o.Equal("backup"))
		o.Expect(sc.Spec.Backups[0].Location).To(o.Equal([]string{"invalid:invalid"}))
		o.Expect(sc.Spec.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Spec.Repairs[0].Name).To(o.Equal("repair"))
		o.Expect(sc.Spec.Repairs[0].Host).To(o.Equal(pointer.Ptr("invalid")))

		framework.By("Waiting for ScyllaCluster to sync task errors with Scylla Manager")
		taskUpdateErrorSyncCtx, taskUpdateErrorSyncCtxCancel := context.WithTimeoutCause(
			ctx,
			utils.ScyllaDBManagerTaskSyncTimeout,
			fmt.Errorf("task update errors have not been propagated to ScyllaCluster %q status in time", naming.ObjRef(sc)),
		)
		defer taskUpdateErrorSyncCtxCancel()

		sc, err = controllerhelpers.WaitForScyllaClusterState(
			taskUpdateErrorSyncCtx,
			f.ScyllaClient().ScyllaV1().ScyllaClusters(sc.Namespace),
			sc.Name,
			controllerhelpers.WaitForStateOptions{},
			backupTaskFailedCond,
			repairTaskFailedCond,
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying that task errors were propagated and task properties retained in status")
		o.Expect(sc.Status.Backups).To(o.HaveLen(1))
		o.Expect(sc.Status.Backups[0].Name).To(o.Equal(sc.Spec.Backups[0].Name))
		o.Expect(sc.Status.Backups[0].ID).NotTo(o.BeNil())
		o.Expect(*sc.Status.Backups[0].ID).To(o.Equal(backupTask.ID))
		o.Expect(sc.Status.Backups[0].Error).NotTo(o.BeNil())
		o.Expect(*sc.Status.Backups[0].Error).NotTo(o.BeEmpty())
		o.Expect(sc.Status.Backups[0].Location).To(o.Equal([]string{validObjectStorageLocation}))
		o.Expect(sc.Status.Repairs).To(o.HaveLen(1))
		o.Expect(sc.Status.Repairs[0].Name).To(o.Equal(sc.Spec.Repairs[0].Name))
		o.Expect(sc.Status.Repairs[0].ID).NotTo(o.BeNil())
		o.Expect(*sc.Status.Repairs[0].ID).To(o.Equal(repairTask.ID))
		o.Expect(sc.Status.Repairs[0].Error).NotTo(o.BeNil())
		o.Expect(*sc.Status.Repairs[0].Error).NotTo(o.BeEmpty())
		o.Expect(sc.Status.Repairs[0].Host).To(o.BeNil())

		framework.By("Verifying that tasks in manager state weren't modified")
		previousBackupTask := backupTask
		backupTasks, err = managerClient.ListTasks(ctx, managerClusterID, "backup", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(backupTasks.TaskListItemSlice).To(o.HaveLen(1))
		backupTask = backupTasks.TaskListItemSlice[0]
		o.Expect(backupTask.Name).To(o.Equal(sc.Status.Backups[0].Name))
		o.Expect(backupTask.ID).To(o.Equal(*sc.Status.Backups[0].ID))
		o.Expect(backupTask.Properties).To(o.Equal(previousBackupTask.Properties))

		previousRepairTask := repairTask
		repairTasks, err = managerClient.ListTasks(ctx, managerClusterID, "repair", false, "", "")
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(repairTasks.TaskListItemSlice).To(o.HaveLen(1))
		repairTask = repairTasks.TaskListItemSlice[0]
		o.Expect(repairTask.Name).To(o.Equal(sc.Status.Repairs[0].Name))
		o.Expect(repairTask.ID).To(o.Equal(*sc.Status.Repairs[0].ID))
		o.Expect(repairTask.Properties).To(o.Equal(previousRepairTask.Properties))
	})
})

func setUpObjectStorageCredentials(ctx context.Context, ns string, nsClient framework.Client, sc *scyllav1.ScyllaCluster, objectStorageSettings framework.ClusterObjectStorageSettings) {
	g.GinkgoHelper()

	o.Expect(objectStorageSettings.Type()).To(o.BeElementOf(framework.ObjectStorageTypeGCS, framework.ObjectStorageTypeS3))
	switch objectStorageSettings.Type() {
	case framework.ObjectStorageTypeGCS:
		gcServiceAccountKey := objectStorageSettings.GCSServiceAccountKey()
		o.Expect(gcServiceAccountKey).NotTo(o.BeEmpty())

		setUpGCSCredentials(ctx, nsClient.KubeClient().CoreV1(), sc, ns, gcServiceAccountKey)

	case framework.ObjectStorageTypeS3:
		s3CredentialsFile := objectStorageSettings.S3CredentialsFile()
		o.Expect(s3CredentialsFile).NotTo(o.BeEmpty())

		setUpS3Credentials(ctx, nsClient.KubeClient().CoreV1(), sc, ns, s3CredentialsFile, objectStorageSettings.S3AgentConfig())

	}
}

func setUpGCSCredentials(ctx context.Context, coreClient corev1client.CoreV1Interface, sc *scyllav1.ScyllaCluster, namespace string, serviceAccountKey []byte) {
	g.GinkgoHelper()

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "gcs-service-account-key-",
		},
		Data: map[string][]byte{
			"gcs-service-account.json": serviceAccountKey,
		},
	}

	secret, err := coreClient.Secrets(namespace).Create(ctx, secret, metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())

	for i := range sc.Spec.Datacenter.Racks {
		sc.Spec.Datacenter.Racks[i].Volumes = append(sc.Spec.Datacenter.Racks[i].Volumes, corev1.Volume{
			Name: "gcs-service-account",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: secret.Name,
					Items: []corev1.KeyToPath{
						{
							Key:  "gcs-service-account.json",
							Path: "gcs-service-account.json",
						},
					},
				},
			},
		})
		sc.Spec.Datacenter.Racks[i].AgentVolumeMounts = append(sc.Spec.Datacenter.Racks[i].AgentVolumeMounts, corev1.VolumeMount{
			Name:      "gcs-service-account",
			ReadOnly:  true,
			MountPath: "/etc/scylla-manager-agent/gcs-service-account.json",
			SubPath:   "gcs-service-account.json",
		})
	}
}

func setUpS3Credentials(ctx context.Context, coreClient corev1client.CoreV1Interface, sc *scyllav1.ScyllaCluster, namespace string, s3CredentialsFile []byte, s3AgentConfig []byte) {
	g.GinkgoHelper()

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "s3-credentials-file-",
		},
		Data: map[string][]byte{
			"credentials": s3CredentialsFile,
		},
	}

	secret, err := coreClient.Secrets(namespace).Create(ctx, secret, metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())

	var agentConfigSecretName string
	if len(s3AgentConfig) > 0 {
		agentConfigSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "s3-agent-config-",
			},
			Data: map[string][]byte{
				naming.ScyllaAgentConfigFileName: s3AgentConfig,
			},
		}

		agentConfigSecret, err = coreClient.Secrets(namespace).Create(ctx, agentConfigSecret, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		agentConfigSecretName = agentConfigSecret.Name
	}

	for i := range sc.Spec.Datacenter.Racks {
		sc.Spec.Datacenter.Racks[i].Volumes = append(sc.Spec.Datacenter.Racks[i].Volumes, corev1.Volume{
			Name: "aws-credentials",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: secret.Name,
					Items: []corev1.KeyToPath{
						{
							Key:  "credentials",
							Path: "credentials",
						},
					},
				},
			},
		})
		sc.Spec.Datacenter.Racks[i].AgentVolumeMounts = append(sc.Spec.Datacenter.Racks[i].AgentVolumeMounts, corev1.VolumeMount{
			Name:      "aws-credentials",
			ReadOnly:  true,
			MountPath: "/var/lib/scylla-manager/.aws/credentials",
			SubPath:   "credentials",
		})

		if len(agentConfigSecretName) > 0 {
			sc.Spec.Datacenter.Racks[i].ScyllaAgentConfig = agentConfigSecretName
		}
	}
}
