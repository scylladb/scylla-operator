//go:build envtest

package controllers

import (
	"context"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	"github.com/scylladb/scylla-operator/pkg/controllermanager"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	podSecurityEnforceLabel = "pod-security.kubernetes.io/enforce"

	customNodeTuningNamespace = "custom-node-tuning"
)

var _ = g.Describe("Node tuning namespace controller", func() {
	g.It("creates the node tuning namespace with the privileged Pod Security level when the operator starts", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager with no NodeConfig")
		runControllerManager(ctx, env)

		g.By("Expecting the node tuning Namespace to be created with the privileged Pod Security level")
		ns := waitForNodeTuningNamespace(ctx, env, naming.DefaultScyllaOperatorNodeTuningNamespace)
		o.Expect(ns.Labels).To(o.HaveKeyWithValue(podSecurityEnforceLabel, "privileged"))
	})

	g.It("creates only the configured node tuning namespace", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager with a custom node tuning namespace")
		runControllerManager(ctx, env, func(options *controllermanager.Options) {
			options.NodeTuningNamespace = customNodeTuningNamespace
		})

		g.By("Expecting the custom Namespace to be created with the privileged Pod Security level and without the label older operators prune by")
		ns := waitForNodeTuningNamespace(ctx, env, customNodeTuningNamespace)
		o.Expect(ns.Labels).To(o.HaveKeyWithValue(podSecurityEnforceLabel, "privileged"))
		o.Expect(ns.Labels).NotTo(o.HaveKey(naming.NodeConfigNameLabel))

		g.By("Expecting the default Namespace not to be created")
		o.Consistently(func(eo o.Gomega) {
			_, err := env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, naming.DefaultScyllaOperatorNodeTuningNamespace, metav1.GetOptions{})
			eo.Expect(apierrors.IsNotFound(err)).To(o.BeTrue(), "expected NotFound, got %v", err)
		}).WithTimeout(5 * time.Second).WithContext(ctx).Should(o.Succeed())
	})

	g.It("keeps the labels of an existing node tuning namespace", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Creating the node tuning Namespace with the baseline Pod Security level")
		ns, err := env.TypedKubeClient().CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: naming.DefaultScyllaOperatorNodeTuningNamespace,
				Labels: map[string]string{
					podSecurityEnforceLabel: "baseline",
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)
		waitForScyllaOperatorConfigSingleton(ctx, env)

		g.By("Expecting the Namespace to keep its labels")
		o.Consistently(func(eo o.Gomega) {
			current, err := env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, ns.Name, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(current.UID).To(o.Equal(ns.UID))
			eo.Expect(current.Labels).To(o.Equal(ns.Labels))
		}).WithTimeout(5 * time.Second).WithContext(ctx).Should(o.Succeed())
	})

	g.It("recreates the node tuning namespace after it's deleted", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)
		ns := waitForNodeTuningNamespace(ctx, env, naming.DefaultScyllaOperatorNodeTuningNamespace)

		g.By("Deleting the node tuning Namespace")
		err := env.TypedKubeClient().CoreV1().Namespaces().Delete(ctx, ns.Name, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		finalizeNamespace(ctx, env, ns.Name)

		g.By("Expecting a new node tuning Namespace to be created")
		o.Eventually(func(eo o.Gomega) {
			current, err := env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, ns.Name, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(current.UID).NotTo(o.Equal(ns.UID))
			eo.Expect(current.Labels).To(o.HaveKeyWithValue(podSecurityEnforceLabel, "privileged"))
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())
	})
})

func waitForNodeTuningNamespace(ctx context.Context, e *envtest.Environment, name string) *corev1.Namespace {
	g.GinkgoHelper()

	var ns *corev1.Namespace
	o.Eventually(func(eo o.Gomega) {
		var err error
		ns, err = e.TypedKubeClient().CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
		eo.Expect(err).NotTo(o.HaveOccurred())
	}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

	return ns
}

// finalizeNamespace finishes the deletion of a terminating Namespace. envtest runs no namespace controller, so
// a deleted Namespace would stay terminating forever. Unlike on a cluster, the objects in the Namespace aren't deleted.
func finalizeNamespace(ctx context.Context, e *envtest.Environment, name string) {
	g.GinkgoHelper()

	ns, err := e.TypedKubeClient().CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())
	o.Expect(ns.DeletionTimestamp).NotTo(o.BeNil())

	ns.Spec.Finalizers = nil
	_, err = e.TypedKubeClient().CoreV1().Namespaces().Finalize(ctx, ns, metav1.UpdateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())
}
