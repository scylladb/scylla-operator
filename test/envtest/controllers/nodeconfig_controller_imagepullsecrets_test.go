//go:build envtest

package controllers

import (
	"context"
	"fmt"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
)

var _ = g.Describe("NodeConfig controller with node tuning image pull secrets", func() {
	g.It("should roll the node tuning image pull secrets out to the node setup DaemonSet without changing ScyllaDB StatefulSets", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)
		waitForScyllaOperatorConfigSingleton(ctx, env)

		g.By("Creating a ScyllaDBDatacenter and waiting for its rack StatefulSet to settle")
		sdc := makeEnvtestScyllaDBDatacenter(env.Namespace(), []string{"rack-a"})
		sdc, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBDatacenters(env.Namespace()).Create(ctx, sdc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		rackStatefulSetName := naming.StatefulSetNameForRack(sdc.Spec.Racks[0], sdc)
		rackStatefulSet := waitForStatefulSet(ctx, env, rackStatefulSetName, scyllaDBDatacenterControllerDefaultEventuallyTimeout)
		markStatefulSetAsRolledOut(ctx, env.TypedKubeClient().AppsV1().StatefulSets(env.Namespace()), rackStatefulSetName)
		o.Consistently(func(co o.Gomega, ctx context.Context) {
			sts, err := env.TypedKubeClient().AppsV1().StatefulSets(env.Namespace()).Get(ctx, rackStatefulSetName, metav1.GetOptions{})
			co.Expect(err).NotTo(o.HaveOccurred())
			co.Expect(sts.Generation).To(o.Equal(rackStatefulSet.Generation))
		}).WithContext(ctx).WithTimeout(scyllaDBDatacenterControllerDefaultConsistentlyTimeout).WithPolling(100 * time.Millisecond).Should(o.Succeed())

		g.By("Creating a NodeConfig")
		nc, err := env.ScyllaClient().ScyllaV1alpha1().NodeConfigs().Create(ctx, &scyllav1alpha1.NodeConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name: "image-pull-secrets",
			},
			Spec: scyllav1alpha1.NodeConfigSpec{
				Placement: scyllav1alpha1.NodeConfigPlacement{
					NodeSelector: map[string]string{
						"envtest-node-config": "image-pull-secrets",
					},
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		daemonSetName := fmt.Sprintf("%s-node-setup", nc.Name)

		g.By("Expecting the node setup DaemonSet to have no image pull secrets")
		waitForNodeSetupDaemonSetImagePullSecrets(ctx, env, daemonSetName, nil)

		for _, imagePullSecrets := range [][]scyllav1alpha1.LocalObjectReference{
			{
				{Name: "registry-a"},
			},
			{
				{Name: "registry-b"},
				{Name: "registry-c"},
			},
			nil,
		} {
			g.By(fmt.Sprintf("Setting the node tuning image pull secrets to %v", imagePullSecrets))
			err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
				soc, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaOperatorConfigs().Get(ctx, naming.SingletonName, metav1.GetOptions{})
				if err != nil {
					return err
				}

				soc.Spec.NodeTuningImagePullSecrets = imagePullSecrets
				_, err = env.ScyllaClient().ScyllaV1alpha1().ScyllaOperatorConfigs().Update(ctx, soc, metav1.UpdateOptions{})
				return err
			})
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("Expecting the node setup DaemonSet to use them")
			waitForNodeSetupDaemonSetImagePullSecrets(ctx, env, daemonSetName, imagePullSecrets)
		}

		g.By("Expecting the rack StatefulSet's Pod template to stay unchanged")
		o.Consistently(func(co o.Gomega, ctx context.Context) {
			sts, err := env.TypedKubeClient().AppsV1().StatefulSets(env.Namespace()).Get(ctx, rackStatefulSetName, metav1.GetOptions{})
			co.Expect(err).NotTo(o.HaveOccurred())
			co.Expect(sts.UID).To(o.Equal(rackStatefulSet.UID))
			co.Expect(equality.Semantic.DeepEqual(sts.Spec.Template, rackStatefulSet.Spec.Template)).To(o.BeTrue(), "the rack StatefulSet's Pod template changed")
		}).WithContext(ctx).WithTimeout(scyllaDBDatacenterControllerDefaultConsistentlyTimeout).WithPolling(100 * time.Millisecond).Should(o.Succeed())
	})
})

// waitForNodeSetupDaemonSetImagePullSecrets waits until the node setup DaemonSet's Pod template has exactly the given
// image pull secrets, and passes the same Secrets to the node setup daemon.
func waitForNodeSetupDaemonSetImagePullSecrets(ctx context.Context, e *envtest.Environment, name string, imagePullSecrets []scyllav1alpha1.LocalObjectReference) {
	g.GinkgoHelper()

	var podImagePullSecrets []corev1.LocalObjectReference
	for _, s := range imagePullSecrets {
		podImagePullSecrets = append(podImagePullSecrets, corev1.LocalObjectReference{
			Name: s.Name,
		})
	}

	o.Eventually(func(eo o.Gomega, ctx context.Context) {
		ds, err := e.TypedKubeClient().AppsV1().DaemonSets(naming.DefaultScyllaOperatorNodeTuningNamespace).Get(ctx, name, metav1.GetOptions{})
		eo.Expect(err).NotTo(o.HaveOccurred())
		eo.Expect(ds.Spec.Template.Spec.ImagePullSecrets).To(o.Equal(podImagePullSecrets))

		eo.Expect(ds.Spec.Template.Spec.Containers).To(o.HaveLen(1))
		eo.Expect(ds.Spec.Template.Spec.Containers[0].Args).To(o.HaveLen(1))
		script := ds.Spec.Template.Spec.Containers[0].Args[0]
		if len(imagePullSecrets) == 0 {
			eo.Expect(script).NotTo(o.ContainSubstring("--image-pull-secret"))
		}
		for _, s := range imagePullSecrets {
			eo.Expect(script).To(o.ContainSubstring(fmt.Sprintf("--image-pull-secret=%q", s.Name)))
		}
	}).WithContext(ctx).WithTimeout(30 * time.Second).WithPolling(100 * time.Millisecond).Should(o.Succeed())
}
