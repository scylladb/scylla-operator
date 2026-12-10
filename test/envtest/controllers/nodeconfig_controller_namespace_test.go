//go:build envtest

package controllers

import (
	"context"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllermanager"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/envtest"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = g.Describe("NodeConfig controller", func() {
	g.It("reports a missing node tuning namespace in its status until the namespace is recreated", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)
		ns := waitForNodeTuningNamespace(ctx, env, naming.DefaultScyllaOperatorNodeTuningNamespace)

		g.By("Creating a Node and a NodeConfig selecting it")
		createNode(ctx, env, "node-tuning-namespace")
		nc := createNodeConfig(ctx, env, "node-tuning-namespace")
		waitForNodeConfigNamespacedSyncs(ctx, env, nc)

		g.By("Deleting the node tuning Namespace")
		err := env.TypedKubeClient().CoreV1().Namespaces().Delete(ctx, ns.Name, metav1.DeleteOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Expecting the NodeConfig to report it's waiting for the Namespace")
		o.Eventually(func(eo o.Gomega) {
			conditions := getNodeConfigConditions(ctx, eo, env, nc)

			namespaceProgressing := apimeta.FindStatusCondition(conditions, "NamespaceControllerProgressing")
			eo.Expect(namespaceProgressing).NotTo(o.BeNil())
			eo.Expect(namespaceProgressing.Status).To(o.Equal(metav1.ConditionTrue))
			eo.Expect(namespaceProgressing.Reason).To(o.Equal("WaitingForNamespace"))
			eo.Expect(namespaceProgressing.Message).To(o.Equal(`NamespaceControllerProgressing: Waiting for Namespace "scylla-operator-node-tuning" to finish terminating and to be recreated.`))

			eo.Expect(apimeta.IsStatusConditionFalse(conditions, "NamespaceControllerDegraded")).To(o.BeTrue())

			progressing := apimeta.FindStatusCondition(conditions, scyllav1alpha1.ProgressingCondition)
			eo.Expect(progressing).NotTo(o.BeNil())
			eo.Expect(progressing.Status).To(o.Equal(metav1.ConditionTrue))
			eo.Expect(progressing.Message).To(o.ContainSubstring(namespaceProgressing.Message))
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		g.By("Finishing the deletion of the Namespace")
		finalizeNamespace(ctx, env, ns.Name)

		g.By("Expecting the Namespace to be recreated and the NodeConfig to stop waiting for it")
		o.Eventually(func(eo o.Gomega) {
			current, err := env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, ns.Name, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(current.UID).NotTo(o.Equal(ns.UID))

			conditions := getNodeConfigConditions(ctx, eo, env, nc)
			eo.Expect(apimeta.IsStatusConditionFalse(conditions, "NamespaceControllerProgressing")).To(o.BeTrue())
			eo.Expect(apimeta.IsStatusConditionFalse(conditions, "NamespaceControllerDegraded")).To(o.BeTrue())
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())
	})

	g.It("doesn't change or delete namespaces", func(ctx g.SpecContext) {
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

		g.By("Creating another Namespace labelled like the node tuning Namespace of older operators")
		otherNS, err := env.TypedKubeClient().CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: "previous-node-tuning",
				Labels: map[string]string{
					naming.NodeConfigNameLabel: naming.NodeConfigAppName,
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)

		g.By("Creating a NodeConfig and waiting for it to be synced")
		nc := createNodeConfig(ctx, env, "keep-namespaces")
		waitForNodeConfigNamespacedSyncs(ctx, env, nc)

		g.By("Expecting the node tuning Namespace to keep its labels")
		current, err := env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, ns.Name, metav1.GetOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(current.UID).To(o.Equal(ns.UID))
		o.Expect(current.Labels).To(o.Equal(ns.Labels))

		g.By("Expecting the other Namespace not to be deleted")
		current, err = env.TypedKubeClient().CoreV1().Namespaces().Get(ctx, otherNS.Name, metav1.GetOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(current.UID).To(o.Equal(otherNS.UID))
		o.Expect(current.DeletionTimestamp).To(o.BeNil())
	})

	g.It("puts the node tuning objects in a custom namespace and leaves the previous namespace alone", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		const previousNamespace = naming.DefaultScyllaOperatorNodeTuningNamespace

		g.By("Creating the ServiceAccount, Roles and RoleBinding a previous operator left in the default namespace")
		_, err := env.TypedKubeClient().CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: previousNamespace,
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		previousLabels := map[string]string{
			naming.NodeConfigNameLabel: naming.NodeConfigAppName,
		}
		previousServiceAccount, err := env.TypedKubeClient().CoreV1().ServiceAccounts(previousNamespace).Create(ctx, &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{
				Name:   naming.PerftuneServiceAccountName,
				Labels: previousLabels,
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		var previousRoles []*rbacv1.Role
		// The controller doesn't require a Role with the second name, so it would prune it if it looked at the
		// previous namespace.
		for _, name := range []string{naming.PerftuneServiceAccountName, "obsolete"} {
			role, err := env.TypedKubeClient().RbacV1().Roles(previousNamespace).Create(ctx, &rbacv1.Role{
				ObjectMeta: metav1.ObjectMeta{
					Name:   name,
					Labels: previousLabels,
				},
			}, metav1.CreateOptions{})
			o.Expect(err).NotTo(o.HaveOccurred())
			previousRoles = append(previousRoles, role)
		}
		previousRoleBinding, err := env.TypedKubeClient().RbacV1().RoleBindings(previousNamespace).Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{
				Name:   naming.PerftuneServiceAccountName,
				Labels: previousLabels,
			},
			RoleRef: rbacv1.RoleRef{
				APIGroup: "rbac.authorization.k8s.io",
				Kind:     "Role",
				Name:     naming.PerftuneServiceAccountName,
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Starting the controller manager with a custom node tuning namespace")
		runControllerManager(ctx, env, func(options *controllermanager.Options) {
			options.NodeTuningNamespace = customNodeTuningNamespace
		})
		waitForNodeTuningNamespace(ctx, env, customNodeTuningNamespace)

		g.By("Creating a Node and a NodeConfig selecting it")
		createNode(ctx, env, "custom-namespace")
		nc := createNodeConfig(ctx, env, "custom-namespace")
		waitForNodeConfigNamespacedSyncs(ctx, env, nc)

		g.By("Expecting the node tuning objects in the custom namespace")
		_, err = env.TypedKubeClient().AppsV1().DaemonSets(customNodeTuningNamespace).Get(ctx, nc.Name+"-node-setup", metav1.GetOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		for _, name := range []string{naming.NodeConfigAppName, naming.PerftuneServiceAccountName, naming.SysctlsServiceAccountName, naming.RlimitsJobServiceAccountName} {
			_, err = env.TypedKubeClient().CoreV1().ServiceAccounts(customNodeTuningNamespace).Get(ctx, name, metav1.GetOptions{})
			o.Expect(err).NotTo(o.HaveOccurred(), name)
		}
		for _, name := range []string{naming.PerftuneServiceAccountName, naming.SysctlsServiceAccountName, naming.RlimitsJobServiceAccountName} {
			_, err = env.TypedKubeClient().RbacV1().Roles(customNodeTuningNamespace).Get(ctx, name, metav1.GetOptions{})
			o.Expect(err).NotTo(o.HaveOccurred(), name)
			rb, err := env.TypedKubeClient().RbacV1().RoleBindings(customNodeTuningNamespace).Get(ctx, name, metav1.GetOptions{})
			o.Expect(err).NotTo(o.HaveOccurred(), name)
			o.Expect(rb.Subjects).To(o.ConsistOf(o.HaveField("Namespace", customNodeTuningNamespace)))
		}

		g.By("Expecting the ClusterRoleBinding to bind the ServiceAccount in the custom namespace")
		o.Eventually(func(eo o.Gomega) {
			crb, err := env.TypedKubeClient().RbacV1().ClusterRoleBindings().Get(ctx, naming.NodeConfigAppName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(crb.Subjects).To(o.Equal([]rbacv1.Subject{
				{
					Kind:      "ServiceAccount",
					Namespace: customNodeTuningNamespace,
					Name:      naming.NodeConfigAppName,
				},
			}))
		}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())

		g.By("Expecting the objects in the previous namespace to stay as they are")
		o.Consistently(func(eo o.Gomega) {
			sa, err := env.TypedKubeClient().CoreV1().ServiceAccounts(previousNamespace).Get(ctx, previousServiceAccount.Name, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(sa.ResourceVersion).To(o.Equal(previousServiceAccount.ResourceVersion))
			for _, previousRole := range previousRoles {
				role, err := env.TypedKubeClient().RbacV1().Roles(previousNamespace).Get(ctx, previousRole.Name, metav1.GetOptions{})
				eo.Expect(err).NotTo(o.HaveOccurred())
				eo.Expect(role.ResourceVersion).To(o.Equal(previousRole.ResourceVersion))
			}
			rb, err := env.TypedKubeClient().RbacV1().RoleBindings(previousNamespace).Get(ctx, previousRoleBinding.Name, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(rb.ResourceVersion).To(o.Equal(previousRoleBinding.ResourceVersion))
		}).WithTimeout(5 * time.Second).WithContext(ctx).Should(o.Succeed())
	})
})

func createNode(ctx context.Context, e *envtest.Environment, nodeConfigName string) *corev1.Node {
	g.GinkgoHelper()

	node, err := e.TypedKubeClient().CoreV1().Nodes().Create(ctx, &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: "node",
			Labels: map[string]string{
				"envtest-node-config": nodeConfigName,
			},
		},
	}, metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())

	return node
}

// createNodeConfig creates a NodeConfig selecting the Nodes created by createNode for it.
func createNodeConfig(ctx context.Context, e *envtest.Environment, name string) *scyllav1alpha1.NodeConfig {
	g.GinkgoHelper()

	nc, err := e.ScyllaClient().ScyllaV1alpha1().NodeConfigs().Create(ctx, &scyllav1alpha1.NodeConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: scyllav1alpha1.NodeConfigSpec{
			Placement: scyllav1alpha1.NodeConfigPlacement{
				NodeSelector: map[string]string{
					"envtest-node-config": name,
				},
			},
		},
	}, metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())

	return nc
}

func getNodeConfigConditions(ctx context.Context, eo o.Gomega, e *envtest.Environment, nc *scyllav1alpha1.NodeConfig) []metav1.Condition {
	current, err := e.ScyllaClient().ScyllaV1alpha1().NodeConfigs().Get(ctx, nc.Name, metav1.GetOptions{})
	eo.Expect(err).NotTo(o.HaveOccurred())
	eo.Expect(current.Status.ObservedGeneration).To(o.Equal(current.Generation))

	return current.Status.Conditions.ToMetaV1Conditions()
}

// waitForNodeConfigNamespacedSyncs waits until the NodeConfig controller has synced the NodeConfig's objects in the
// node tuning Namespace, which it does only when the Namespace exists.
func waitForNodeConfigNamespacedSyncs(ctx context.Context, e *envtest.Environment, nc *scyllav1alpha1.NodeConfig) {
	g.GinkgoHelper()

	o.Eventually(func(eo o.Gomega) {
		conditions := getNodeConfigConditions(ctx, eo, e, nc)
		eo.Expect(apimeta.IsStatusConditionFalse(conditions, "NamespaceControllerProgressing")).To(o.BeTrue())
		for _, conditionType := range []string{
			"RoleControllerDegraded",
			"ServiceAccountControllerDegraded",
			"RoleBindingControllerDegraded",
			"DaemonSetControllerDegraded",
			"ConfigMapControllerDegraded",
		} {
			eo.Expect(apimeta.IsStatusConditionFalse(conditions, conditionType)).To(o.BeTrue(), conditionType)
		}
	}).WithTimeout(30 * time.Second).WithContext(ctx).Should(o.Succeed())
}
