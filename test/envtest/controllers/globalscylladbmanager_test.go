//go:build envtest

package controllers

import (
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1"
	"github.com/scylladb/scylla-operator/pkg/controllermanager"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = g.Describe("Global ScyllaDB Manager integration", func() {
	g.It("registers clusters only while the ScyllaDB Manager Service exists and doesn't block deletions once it's removed", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Creating the ScyllaDB Manager namespace without the ScyllaDB Manager Service")
		_, err := env.TypedKubeClient().CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: naming.DefaultGlobalScyllaDBManagerNamespace,
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)

		sc := newBasicScyllaCluster("global-manager", env.Namespace())
		sc.Spec.Repairs = []scyllav1.RepairTaskSpec{
			{
				TaskSpec: scyllav1.TaskSpec{
					Name: "weekly",
				},
			},
		}
		_, sdc := createScyllaClusterAndWaitForScyllaDBDatacenterToExist(ctx, env, sc)

		g.By("Waiting for the ScyllaDBManagerTask to get its finalizer")
		var smtName string
		o.Eventually(func(eo o.Gomega) {
			smts, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerTasks(env.Namespace()).List(ctx, metav1.ListOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(smts.Items).To(o.HaveLen(1))
			eo.Expect(smts.Items[0].Finalizers).To(o.ContainElement(naming.ScyllaDBManagerTaskFinalizer))
			smtName = smts.Items[0].Name
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		smcrName, err := naming.ScyllaDBManagerClusterRegistrationNameForScyllaDBDatacenter(sdc)
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Creating the ScyllaDB Manager Service")
		_, err = env.TypedKubeClient().CoreV1().Services(naming.DefaultGlobalScyllaDBManagerNamespace).Create(ctx, newGlobalScyllaDBManagerService(), metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the ScyllaDBManagerClusterRegistration to be created with its finalizer")
		o.Eventually(func(eo o.Gomega) {
			smcr, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(env.Namespace()).Get(ctx, smcrName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(smcr.Finalizers).To(o.ContainElement(naming.ScyllaDBManagerClusterRegistrationFinalizer))
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		g.By("Deleting the ScyllaDB Manager Service and keeping its namespace")
		err = env.TypedKubeClient().CoreV1().Services(naming.DefaultGlobalScyllaDBManagerNamespace).Delete(ctx, naming.ScyllaManagerServiceName, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the ScyllaDBManagerClusterRegistration to be deleted without reaching ScyllaDB Manager")
		o.Eventually(func(eo o.Gomega) {
			_, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(env.Namespace()).Get(ctx, smcrName, metav1.GetOptions{})
			eo.Expect(apierrors.IsNotFound(err)).To(o.BeTrue(), "expected NotFound, got %v", err)
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		// Envtest runs no namespace controller, so the objects a namespace deletion would delete are deleted directly.
		g.By("Deleting the ScyllaCluster and its ScyllaDBManagerTask")
		err = env.ScyllaClient().ScyllaV1().ScyllaClusters(env.Namespace()).Delete(ctx, sc.Name, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		err = env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerTasks(env.Namespace()).Delete(ctx, smtName, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the ScyllaDBManagerTask to be deleted")
		o.Eventually(func(eo o.Gomega) {
			_, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerTasks(env.Namespace()).Get(ctx, smtName, metav1.GetOptions{})
			eo.Expect(apierrors.IsNotFound(err)).To(o.BeTrue(), "expected NotFound, got %v", err)
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())
	})

	g.It("registers clusters with the ScyllaDB Manager instance in the namespace it's configured with", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		const globalScyllaDBManagerNamespace = "my-scylla-manager"

		g.By("Creating both ScyllaDB Manager namespaces and a ScyllaDB Manager Service in the default one only")
		for _, ns := range []string{naming.DefaultGlobalScyllaDBManagerNamespace, globalScyllaDBManagerNamespace} {
			_, err := env.TypedKubeClient().CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: ns,
				},
			}, metav1.CreateOptions{})
			o.Expect(err).NotTo(o.HaveOccurred())
		}
		_, err := env.TypedKubeClient().CoreV1().Services(naming.DefaultGlobalScyllaDBManagerNamespace).Create(ctx, newGlobalScyllaDBManagerService(), metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Starting the controller manager with another ScyllaDB Manager namespace")
		runControllerManager(ctx, env, func(options *controllermanager.Options) {
			options.GlobalScyllaDBManagerNamespace = globalScyllaDBManagerNamespace
		})

		sc := newBasicScyllaCluster("global-manager", env.Namespace())
		_, sdc := createScyllaClusterAndWaitForScyllaDBDatacenterToExist(ctx, env, sc)

		smcrName, err := naming.ScyllaDBManagerClusterRegistrationNameForScyllaDBDatacenter(sdc)
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting no ScyllaDBManagerClusterRegistration for the ScyllaDB Manager Service in the default namespace")
		o.Consistently(func(eo o.Gomega) {
			_, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(env.Namespace()).Get(ctx, smcrName, metav1.GetOptions{})
			eo.Expect(apierrors.IsNotFound(err)).To(o.BeTrue(), "expected NotFound, got %v", err)
		}).WithTimeout(5 * time.Second).WithContext(ctx).Should(o.Succeed())

		g.By("Creating the ScyllaDB Manager Service in the namespace the operator is configured with")
		_, err = env.TypedKubeClient().CoreV1().Services(globalScyllaDBManagerNamespace).Create(ctx, newGlobalScyllaDBManagerService(), metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the ScyllaDBManagerClusterRegistration to be created with its finalizer")
		o.Eventually(func(eo o.Gomega) {
			smcr, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(env.Namespace()).Get(ctx, smcrName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(smcr.Finalizers).To(o.ContainElement(naming.ScyllaDBManagerClusterRegistrationFinalizer))
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		g.By("Deleting the ScyllaDB Manager Service in the namespace the operator is configured with")
		err = env.TypedKubeClient().CoreV1().Services(globalScyllaDBManagerNamespace).Delete(ctx, naming.ScyllaManagerServiceName, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the ScyllaDBManagerClusterRegistration to be deleted without reaching ScyllaDB Manager")
		o.Eventually(func(eo o.Gomega) {
			_, err := env.ScyllaClient().ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(env.Namespace()).Get(ctx, smcrName, metav1.GetOptions{})
			eo.Expect(apierrors.IsNotFound(err)).To(o.BeTrue(), "expected NotFound, got %v", err)
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())
	})
})

func newGlobalScyllaDBManagerService() *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name: naming.ScyllaManagerServiceName,
		},
		Spec: corev1.ServiceSpec{
			Ports: []corev1.ServicePort{
				{
					Name: "api",
					Port: 80,
				},
			},
		},
	}
}
