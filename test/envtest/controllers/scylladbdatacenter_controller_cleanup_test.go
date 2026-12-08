//go:build envtest

package controllers

import (
	"context"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = g.Describe("ScyllaDBDatacenter controller cleanup Jobs", func() {
	const rackName = "rack-a"

	var env *envtest.Environment
	g.BeforeEach(func(ctx g.SpecContext) {
		env = envtest.Setup(ctx)
	})

	// A cleanup Job created without the image pull secrets, e.g. by an operator version that didn't set them, can't
	// pull its image from a private registry and never completes. It has to be replaced with one that has them.
	g.It("should replace a cleanup Job without the image pull secrets of the ScyllaDBDatacenter", func(ctx g.SpecContext) {
		g.By("Running ScyllaDBDatacenter controller")
		runScyllaDBDatacenterController(ctx, env)

		g.By("Creating ScyllaOperatorConfig singleton")
		createScyllaOperatorConfig(ctx, env)

		g.By("Creating a ScyllaDBDatacenter without image pull secrets")
		sdc := makeEnvtestScyllaDBDatacenter(env.Namespace(), []string{rackName})
		sdc, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBDatacenters(env.Namespace()).Create(ctx, sdc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Waiting for the rack StatefulSet and marking it as rolled out")
		statefulSets := env.TypedKubeClient().AppsV1().StatefulSets(env.Namespace())
		rackStatefulSetName := naming.StatefulSetNameForRack(sdc.Spec.Racks[0], sdc)
		rackStatefulSet := waitForStatefulSet(ctx, env, rackStatefulSetName, scyllaDBDatacenterControllerDefaultEventuallyTimeout)
		memberServiceName := naming.MemberServiceName(sdc.Spec.Racks[0], sdc, 0)
		waitForService(ctx, env, memberServiceName, scyllaDBDatacenterControllerDefaultEventuallyTimeout)
		markStatefulSetAsRolledOut(ctx, statefulSets, rackStatefulSetName)

		g.By("Creating the member Pod and reporting a token ring hash for it in place of the sidecar, so that its cleanup Job is created")
		createMemberPod(ctx, env, rackStatefulSet, 0, sdc.Spec.ScyllaDB.Image)
		setServiceAnnotations(ctx, env, memberServiceName, map[string]string{
			naming.HostIDAnnotation:               rackName + "-0",
			naming.CurrentTokenRingHashAnnotation: envtestTokenRingHash,
		})

		g.By("Waiting for the cleanup Job to be created without image pull secrets")
		jobs := env.TypedKubeClient().BatchV1().Jobs(env.Namespace())
		cleanupJobName := naming.CleanupJobForService(memberServiceName)
		var staleJobUID string
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			job, err := jobs.Get(ctx, cleanupJobName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(job.Spec.Template.Spec.ImagePullSecrets).To(o.BeEmpty())
			staleJobUID = string(job.UID)
		}).WithContext(ctx).WithTimeout(scyllaDBDatacenterControllerDefaultEventuallyTimeout).WithPolling(100 * time.Millisecond).Should(o.Succeed())

		g.By("Setting image pull secrets on the ScyllaDBDatacenter")
		imagePullSecrets := []corev1.LocalObjectReference{
			{
				Name: "pull-secret",
			},
		}
		updateScyllaDBDatacenter(ctx, env, sdc.Name, func(sdc *scyllav1alpha1.ScyllaDBDatacenter) {
			sdc.Spec.ImagePullSecrets = imagePullSecrets
		})

		// The controller only applies cleanup Jobs once the StatefulSets are rolled out.
		g.By("Waiting for the rack StatefulSet to get the image pull secrets and marking it as rolled out")
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			sts, err := statefulSets.Get(ctx, rackStatefulSetName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(sts.Spec.Template.Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets))
		}).WithContext(ctx).WithTimeout(scyllaDBDatacenterControllerDefaultEventuallyTimeout).WithPolling(100 * time.Millisecond).Should(o.Succeed())
		markStatefulSetAsRolledOut(ctx, statefulSets, rackStatefulSetName)

		g.By("Waiting for the cleanup Job to be replaced with one that has the image pull secrets")
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			job, err := jobs.Get(ctx, cleanupJobName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(string(job.UID)).NotTo(o.Equal(staleJobUID))
			eo.Expect(job.Spec.Template.Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets))
		}).WithContext(ctx).WithTimeout(scyllaDBDatacenterControllerDefaultEventuallyTimeout).WithPolling(100 * time.Millisecond).Should(o.Succeed())
	})
})
