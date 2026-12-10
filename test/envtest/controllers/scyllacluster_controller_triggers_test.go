//go:build envtest

package controllers

import (
	"context"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controller/scyllacluster"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	apimachineryutilintstr "k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// scyllaClusterTriggerFixture is the state the trigger rows change: a ScyllaCluster with a repair task, with the
// ScyllaDBDatacenter and the ScyllaDBManagerTask the controller created for it, and another ScyllaCluster in the same
// namespace that no row may enqueue.
type scyllaClusterTriggerFixture struct {
	triggerActions

	env      *envtest.Environment
	recorder *reconcileRecorder

	cluster      *scyllav1.ScyllaCluster
	datacenter   *scyllav1alpha1.ScyllaDBDatacenter
	otherCluster *scyllav1.ScyllaCluster
}

// controlledObjectMeta returns the metadata of an object of the given name controlled by the fixture's cluster.
func (f *scyllaClusterTriggerFixture) controlledObjectMeta(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:      name,
		Namespace: f.env.Namespace(),
		OwnerReferences: []metav1.OwnerReference{
			*metav1.NewControllerRef(f.cluster, scyllav1.GroupVersion.WithKind("ScyllaCluster")),
		},
	}
}

// datacenterRegistration returns the ScyllaDBManagerClusterRegistration named for the cluster's ScyllaDBDatacenter.
func (f *scyllaClusterTriggerFixture) datacenterRegistration() *scyllav1alpha1.ScyllaDBManagerClusterRegistration {
	g.GinkgoHelper()

	name, err := naming.ScyllaDBManagerClusterRegistrationNameForScyllaDBDatacenter(f.datacenter)
	o.Expect(err).NotTo(o.HaveOccurred())

	return makeScyllaClusterTriggerClusterRegistration(f.env.Namespace(), name, f.datacenter.Name)
}

// repairTask returns the ScyllaDBManagerTask the controller created for the cluster's repair task.
func (f *scyllaClusterTriggerFixture) repairTask(ctx context.Context) *scyllav1alpha1.ScyllaDBManagerTask {
	g.GinkgoHelper()

	tasks := &scyllav1alpha1.ScyllaDBManagerTaskList{}
	err := f.client.List(ctx, tasks, client.InNamespace(f.env.Namespace()), client.MatchingLabels{
		naming.ClusterNameLabel: f.cluster.Name,
	})
	o.Expect(err).NotTo(o.HaveOccurred())
	o.Expect(tasks.Items).To(o.HaveLen(1))

	return &tasks.Items[0]
}

// These rows check which ScyllaClusters each kind of change reconciles. The rows run in order against one fixture,
// and a failing row doesn't stop the rest, so every broken watch is reported at once.
var _ = g.Describe("ScyllaClusterController triggers", g.Ordered, g.ContinueOnFailure, func() {
	const (
		clusterName      = "envtest-sc"
		otherClusterName = "envtest-other-sc"
		newClusterName   = "envtest-new-sc"
	)

	var f *scyllaClusterTriggerFixture

	g.BeforeAll(func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)
		recorder := &reconcileRecorder{}

		g.By("Running ScyllaCluster controller with a reconcile observer")
		// A setup node's context ends with the node; the controller runs for the whole container. Cleanups run in
		// reverse order, so the context is cancelled before the runner's cleanup waits for the controller to stop.
		controllerCtx, cancel := context.WithCancel(context.Background())
		runScyllaClusterController(controllerCtx, env, scyllacluster.WithOnReconcile(recorder.observe))
		g.DeferCleanup(cancel)

		sc := newBasicScyllaCluster(clusterName, env.Namespace())
		sc.Spec.Repairs = []scyllav1.RepairTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					Name: "weekly",
				},
			},
		}
		cluster, datacenter := createScyllaClusterAndWaitForScyllaDBDatacenterToExist(ctx, env, sc)
		otherCluster, _ := createScyllaClusterAndWaitForScyllaDBDatacenterToExist(ctx, env, newBasicScyllaCluster(otherClusterName, env.Namespace()))

		f = &scyllaClusterTriggerFixture{
			triggerActions: triggerActions{client: env.KubeClient()},
			env:            env,
			recorder:       recorder,
			cluster:        cluster,
			datacenter:     datacenter,
			otherCluster:   otherCluster,
		}
	})

	g.DescribeTable("reconciles the ScyllaClusters a change concerns",
		func(ctx g.SpecContext, row triggerRow[*scyllaClusterTriggerFixture]) {
			runTriggerRow(ctx, f.recorder, f, row)
		},

		g.Entry("ScyllaCluster creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, newBasicScyllaCluster(newClusterName, f.env.Namespace()))
			},
			expected: []string{newClusterName},
		}),
		g.Entry("ScyllaCluster update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, f.cluster.DeepCopy())
			},
			expected: []string{clusterName},
		}),
		g.Entry("ScyllaCluster deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &scyllav1.ScyllaCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      newClusterName,
						Namespace: f.env.Namespace(),
					},
				})
			},
			expected: []string{newClusterName},
		}),

		// The rows below cover the handlers that enqueue the controller of the object. Most of them create, update and
		// delete an object named trigger, which carries no ScyllaCluster labels, so the controller doesn't release it.
		// The controller does release a controlled ScyllaDBDatacenter without them, so the trigger one carries them.
		g.Entry("controlled ScyllaDBDatacenter creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, makeEnvtestScyllaDBDatacenter(f.env.Namespace(), []string{"rack-a"}, func(sdc *scyllav1alpha1.ScyllaDBDatacenter) {
					sdc.ObjectMeta = f.controlledObjectMeta("trigger")
					sdc.Labels = map[string]string{
						naming.ClusterNameLabel: f.cluster.Name,
					}
				}))
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ScyllaDBDatacenter update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, f.datacenter.DeepCopy())
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ScyllaDBDatacenter deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &scyllav1alpha1.ScyllaDBDatacenter{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Service creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &corev1.Service{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					Spec: corev1.ServiceSpec{
						ClusterIP: corev1.ClusterIPNone,
					},
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Service update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &corev1.Service{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Service deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &corev1.Service{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Secret creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &corev1.Secret{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Secret update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &corev1.Secret{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Secret deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &corev1.Secret{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ConfigMap creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &corev1.ConfigMap{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ConfigMap update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &corev1.ConfigMap{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ConfigMap deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &corev1.ConfigMap{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ServiceAccount creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &corev1.ServiceAccount{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ServiceAccount update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &corev1.ServiceAccount{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ServiceAccount deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &corev1.ServiceAccount{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled RoleBinding creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &rbacv1.RoleBinding{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					RoleRef: rbacv1.RoleRef{
						APIGroup: rbacv1.GroupName,
						Kind:     "ClusterRole",
						Name:     "envtest",
					},
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled RoleBinding update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &rbacv1.RoleBinding{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled RoleBinding deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &rbacv1.RoleBinding{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled StatefulSet creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				sts := makeEnvtestForeignStatefulSet(f.env.Namespace(), "trigger", nil)
				sts.ObjectMeta = f.controlledObjectMeta(sts.Name)
				f.create(ctx, sts)
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled StatefulSet update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &appsv1.StatefulSet{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled StatefulSet deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &appsv1.StatefulSet{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled PodDisruptionBudget creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &policyv1.PodDisruptionBudget{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					Spec:       makeEnvtestPodDisruptionBudgetSpec(new(apimachineryutilintstr.FromInt32(1))),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled PodDisruptionBudget update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &policyv1.PodDisruptionBudget{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled PodDisruptionBudget deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &policyv1.PodDisruptionBudget{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Ingress creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &networkingv1.Ingress{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					Spec:       makeEnvtestIngressSpec("trigger.envtest.scylladb.local"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Ingress update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &networkingv1.Ingress{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Ingress deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, &networkingv1.Ingress{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Job creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &batchv1.Job{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					Spec: batchv1.JobSpec{
						Template: corev1.PodTemplateSpec{
							Spec: corev1.PodSpec{
								RestartPolicy: corev1.RestartPolicyNever,
								Containers: []corev1.Container{
									{
										Name:  "trigger",
										Image: "trigger:envtest",
									},
								},
							},
						},
					},
				})
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled Job update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, &batchv1.Job{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				})
			},
			expected: []string{clusterName},
		}),
		// By default, deleting a Job orphans its Pods through a finalizer that only the garbage collector removes.
		g.Entry("controlled Job deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				err := f.client.Delete(ctx, &batchv1.Job{
					ObjectMeta: f.controlledObjectMeta("trigger"),
				}, client.PropagationPolicy(metav1.DeletePropagationBackground))
				o.Expect(err).NotTo(o.HaveOccurred())
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ScyllaDBManagerTask creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &scyllav1alpha1.ScyllaDBManagerTask{
					ObjectMeta: f.controlledObjectMeta("trigger"),
					Spec: scyllav1alpha1.ScyllaDBManagerTaskSpec{
						ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
							Kind: scyllav1alpha1.ScyllaDBDatacenterGVK.Kind,
							Name: f.datacenter.Name,
						},
						Type:   scyllav1alpha1.ScyllaDBManagerTaskTypeRepair,
						Repair: &scyllav1alpha1.ScyllaDBManagerRepairTaskOptions{},
					},
				})
			},
			expected: []string{clusterName},
		}),
		// The controller releases the trigger task, which carries no ScyllaCluster labels, and would prune any task
		// not in the cluster's spec, so the rows below change the task of the cluster's repair, which it recreates.
		g.Entry("controlled ScyllaDBManagerTask update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, f.repairTask(ctx))
			},
			expected: []string{clusterName},
		}),
		g.Entry("controlled ScyllaDBManagerTask deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, f.repairTask(ctx))
			},
			expected: []string{clusterName},
		}),
		g.Entry("ConfigMap controlled by another controller creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:            "foreign",
						Namespace:       f.env.Namespace(),
						OwnerReferences: []metav1.OwnerReference{makeEnvtestForeignControllerRef()},
					},
				})
			},
		}),

		// The ScyllaDBManagerClusterRegistration handler enqueues the ScyllaClusters whose ScyllaDBDatacenter the
		// registration is named for.
		g.Entry("ScyllaDBManagerClusterRegistration of the datacenter creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, f.datacenterRegistration())
			},
			expected: []string{clusterName},
		}),
		g.Entry("ScyllaDBManagerClusterRegistration of the datacenter update", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.annotate(ctx, f.datacenterRegistration())
			},
			expected: []string{clusterName},
		}),
		g.Entry("ScyllaDBManagerClusterRegistration of the datacenter deletion", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.delete(ctx, f.datacenterRegistration())
			},
			expected: []string{clusterName},
		}),
		g.Entry("unrelated ScyllaDBManagerClusterRegistration creation", triggerRow[*scyllaClusterTriggerFixture]{
			change: func(ctx context.Context, f *scyllaClusterTriggerFixture) {
				f.create(ctx, makeScyllaClusterTriggerClusterRegistration(f.env.Namespace(), "unrelated", "unrelated"))
			},
		}),
	)
})

func makeScyllaClusterTriggerClusterRegistration(namespace, name, datacenterName string) *scyllav1alpha1.ScyllaDBManagerClusterRegistration {
	return &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				naming.GlobalScyllaDBManagerLabel: naming.LabelValueTrue,
			},
		},
		Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
			ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
				Kind: scyllav1alpha1.ScyllaDBDatacenterGVK.Kind,
				Name: datacenterName,
			},
		},
	}
}
