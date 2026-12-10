// Copyright (C) 2026 ScyllaDB

package nodeconfig

import (
	"context"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/scylladb/scylla-operator/test/e2e/utils"
	utilsv1alpha1 "github.com/scylladb/scylla-operator/test/e2e/utils/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	apimachineryutilsets "k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/util/retry"
)

// These specs expect the operator and every image it runs to be installed from a private registry that requires
// credentials, and the nodes to have none. A Pod can then only pull its images with the pull secrets it's given.
// A NodeConfig holds back the ScyllaDB Pods on the nodes it tunes, so these specs run alone.
var _ = g.Describe("NodeConfig with a private registry", framework.SuiteKindPrivateRegistry, g.Serial, func() {
	var f *framework.Framework

	g.BeforeEach(func(ctx context.Context) {
		f = framework.NewFramework(ctx, "nodeconfig")
	})

	g.It("should pull node tuning images using the ScyllaOperatorConfig's node tuning image pull secrets", func(ctx g.SpecContext) {
		framework.By("Creating a pull Secret in the node tuning namespace")
		secret, err := utils.CreatePrivateRegistryPullSecret(ctx, f.KubeAdminClient().CoreV1().Secrets(naming.DefaultScyllaOperatorNodeTuningNamespace))
		o.Expect(err).NotTo(o.HaveOccurred())
		g.DeferCleanup(func(ctx context.Context) {
			err := f.KubeAdminClient().CoreV1().Secrets(secret.Namespace).Delete(ctx, secret.Name, metav1.DeleteOptions{})
			o.Expect(err).NotTo(o.HaveOccurred())
		})
		imagePullSecrets := []corev1.LocalObjectReference{
			{
				Name: secret.Name,
			},
		}

		// A NodeConfig holds back the ScyllaDB Pods on the nodes it tunes. No other specs run alongside these, but
		// ScyllaDB Manager's ScyllaDB Pods do. Tuning a ScyllaDB worker node without any ScyllaDB Pods leaves them alone,
		// and it keeps a single node setup Pod and a single Pod of each tuning Job.
		framework.By("Finding a ScyllaDB worker node without ScyllaDB Pods")
		scyllaDBPodList, err := f.KubeAdminClient().CoreV1().Pods(corev1.NamespaceAll).List(ctx, metav1.ListOptions{
			LabelSelector: naming.ScyllaSelector().String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		nodesWithScyllaDBPods := apimachineryutilsets.New[string]()
		for _, pod := range scyllaDBPodList.Items {
			nodesWithScyllaDBPods.Insert(pod.Spec.NodeName)
		}
		scyllaDBNodes, err := f.KubeAdminClient().CoreV1().Nodes().List(ctx, metav1.ListOptions{
			LabelSelector: "scylla.scylladb.com/node-type=scylla",
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		var hostname string
		for _, node := range scyllaDBNodes.Items {
			if !nodesWithScyllaDBPods.Has(node.Name) {
				hostname = node.Labels[corev1.LabelHostname]
				break
			}
		}
		o.Expect(hostname).NotTo(o.BeEmpty(), "there is no ScyllaDB worker node without ScyllaDB Pods")
		// ScyllaDB worker nodes are dedicated to ScyllaDB with a taint. Pinning the Pods to the node by its hostname is
		// enough.
		tolerations := []corev1.Toleration{
			{
				Operator: corev1.TolerationOpExists,
			},
		}

		framework.By("Creating a NodeConfig for that node")
		nc, err := f.ScyllaAdminClient().ScyllaV1alpha1().NodeConfigs().Create(ctx, &scyllav1alpha1.NodeConfig{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "private-registry-",
			},
			Spec: scyllav1alpha1.NodeConfigSpec{
				Placement: scyllav1alpha1.NodeConfigPlacement{
					NodeSelector: map[string]string{
						corev1.LabelHostname: hostname,
					},
					Tolerations: tolerations,
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())
		g.DeferCleanup(func(ctx context.Context) {
			err := f.ScyllaAdminClient().ScyllaV1alpha1().NodeConfigs().Delete(ctx, nc.Name, metav1.DeleteOptions{})
			o.Expect(err).NotTo(o.HaveOccurred())
		})

		nodeSetupPodSelector := labels.SelectorFromSet(map[string]string{
			naming.NodeConfigNameLabel: nc.Name,
			"app.kubernetes.io/name":   naming.NodeConfigAppName,
		})

		framework.By("Waiting for the node setup Pod to fail pulling its image for lack of credentials")
		pullFailureCtx, pullFailureCtxCancel := context.WithTimeout(ctx, nodeConfigRolloutTimeout)
		defer pullFailureCtxCancel()
		_, err = utils.WaitForPodImagePullFailure(
			pullFailureCtx,
			f.KubeAdminClient().CoreV1().Pods(naming.DefaultScyllaOperatorNodeTuningNamespace),
			nodeSetupPodSelector,
			"authorization failed",
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Setting the node tuning image pull secrets of the ScyllaOperatorConfig")
		rc := framework.NewRestoringCleaner(
			ctx,
			f.AdminClientConfig(),
			f.KubeAdminClient(),
			f.DynamicAdminClient(),
			socResourceInfo,
			"",
			naming.SingletonName,
			framework.RestoreStrategyUpdate,
		)
		f.AddCleaners(rc)
		err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
			soc, err := f.ScyllaAdminClient().ScyllaV1alpha1().ScyllaOperatorConfigs().Get(ctx, naming.SingletonName, metav1.GetOptions{})
			if err != nil {
				return err
			}

			soc.Spec.NodeTuningImagePullSecrets = []scyllav1alpha1.LocalObjectReference{
				{
					Name: secret.Name,
				},
			}
			_, err = f.ScyllaAdminClient().ScyllaV1alpha1().ScyllaOperatorConfigs().Update(ctx, soc, metav1.UpdateOptions{})
			return err
		})
		o.Expect(err).NotTo(o.HaveOccurred())

		// The Pod that failed to pull has to be replaced first, or waiting for the pull fails on it right away.
		framework.By("Waiting for the node setup Pod to be replaced with one that has the image pull secrets")
		o.Eventually(func(eo o.Gomega) {
			pods, err := f.KubeAdminClient().CoreV1().Pods(naming.DefaultScyllaOperatorNodeTuningNamespace).List(ctx, metav1.ListOptions{
				LabelSelector: nodeSetupPodSelector.String(),
			})
			eo.Expect(err).NotTo(o.HaveOccurred())
			eo.Expect(pods.Items).To(o.HaveLen(1))
			eo.Expect(pods.Items[0].Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets))
		}).WithContext(ctx).WithTimeout(nodeConfigRolloutTimeout).WithPolling(time.Second).Should(o.Succeed())

		framework.By("Creating a pull Secret for the ScyllaDBDatacenter")
		sdcSecret, err := utils.CreatePrivateRegistryPullSecret(ctx, f.KubeClient().CoreV1().Secrets(f.Namespace()))
		o.Expect(err).NotTo(o.HaveOccurred())

		// Node tuning creates the container Jobs only for a running ScyllaDB Pod on a tuned node. It tunes the
		// containers of Guaranteed Pods only, and it needs the static CPU manager to find their CPUs.
		framework.By("Creating a Guaranteed ScyllaDBDatacenter on that node")
		sdc := f.GetGuaranteedScyllaDBDatacenter()
		sdc.Spec.ImagePullSecrets = []corev1.LocalObjectReference{
			{
				Name: sdcSecret.Name,
			},
		}
		sdc.Spec.RackTemplate.Placement = &scyllav1alpha1.Placement{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{
						{
							MatchExpressions: []corev1.NodeSelectorRequirement{
								{
									Key:      corev1.LabelHostname,
									Operator: corev1.NodeSelectorOpIn,
									Values:   []string{hostname},
								},
							},
						},
					},
				},
			},
			Tolerations: tolerations,
		}
		sdc, err = f.ScyllaClient().ScyllaV1alpha1().ScyllaDBDatacenters(f.Namespace()).Create(ctx, sdc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for the ScyllaDB Pod to pull its images")
		sdcPullCtx, sdcPullCtxCancel := utilsv1alpha1.ContextForRollout(ctx, sdc)
		defer sdcPullCtxCancel()
		scyllaDBPods, err := utils.WaitForPodsToPullImages(
			sdcPullCtx,
			f.KubeClient().CoreV1().Pods(f.Namespace()),
			labels.SelectorFromSet(naming.ScyllaDBNodePodsSelectorLabels(sdc)),
			int(utilsv1alpha1.GetNodeCount(sdc)),
		)
		o.Expect(err).NotTo(o.HaveOccurred())
		for _, pod := range scyllaDBPods {
			o.Expect(pod.Status.QOSClass).To(o.Equal(corev1.PodQOSGuaranteed))
		}

		// The sysctls and rlimits Jobs run the operator image, and the perftune Jobs run the ScyllaDB utils image.
		// Only pulls are checked: the container Jobs can't complete on every kind cluster.
		for _, tc := range []struct {
			name     string
			selector labels.Selector
		}{
			{
				name:     "node setup",
				selector: nodeSetupPodSelector,
			},
			{
				name: "sysctls Job",
				selector: labels.SelectorFromSet(map[string]string{
					naming.NodeConfigNameLabel:    nc.Name,
					naming.NodeConfigJobTypeLabel: string(naming.NodeConfigJobTypeNodeSysctls),
				}),
			},
			{
				name: "node perftune Job",
				selector: labels.SelectorFromSet(map[string]string{
					naming.NodeConfigNameLabel:    nc.Name,
					naming.NodeConfigJobTypeLabel: string(naming.NodeConfigJobTypeNodePerftune),
				}),
			},
			{
				name: "container perftune Job",
				selector: labels.SelectorFromSet(map[string]string{
					naming.NodeConfigNameLabel:    nc.Name,
					naming.NodeConfigJobTypeLabel: string(naming.NodeConfigJobTypeContainerPerftune),
				}),
			},
			{
				name: "rlimits Job",
				selector: labels.SelectorFromSet(map[string]string{
					naming.NodeConfigNameLabel:    nc.Name,
					naming.NodeConfigJobTypeLabel: string(naming.NodeConfigJobTypeContainerResourceLimits),
				}),
			},
		} {
			framework.By("Waiting for the %s Pod to pull its images", tc.name)
			pullCtx, pullCtxCancel := context.WithTimeout(ctx, nodeConfigRolloutTimeout)
			pods, err := utils.WaitForPodsToPullImages(
				pullCtx,
				f.KubeAdminClient().CoreV1().Pods(naming.DefaultScyllaOperatorNodeTuningNamespace),
				tc.selector,
				1,
			)
			pullCtxCancel()
			o.Expect(err).NotTo(o.HaveOccurred())
			for _, pod := range pods {
				o.Expect(pod.Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets))
				utils.ExpectImagesInPrivateRegistry(utils.PodImages(pod)...)
			}
		}
	})
})
