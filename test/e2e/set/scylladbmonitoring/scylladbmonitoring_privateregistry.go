// Copyright (C) 2026 ScyllaDB

package scylladbmonitoring

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/pointer"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/scylladb/scylla-operator/test/e2e/utils"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
)

// These specs expect the operator and every image it runs, Grafana and Prometheus included, to be installed from a
// private registry that requires credentials, and the nodes to have none. A Pod can then only pull its images with the
// pull secrets it's given. The ScyllaDBMonitorings scrape a ScyllaCluster that doesn't exist, as pulling ScyllaDB
// images is covered by the ScyllaDBDatacenter specs.
var _ = g.Describe("ScyllaDBMonitoring with a private registry", framework.SuiteKindPrivateRegistry, func() {
	var f *framework.Framework

	g.BeforeEach(func(ctx context.Context) {
		f = framework.NewFramework(ctx, "scylladbmonitoring")
	})

	createManagedScyllaDBMonitoring := func(ctx context.Context, imagePullSecrets []scyllav1alpha1.LocalObjectReference) *scyllav1alpha1.ScyllaDBMonitoring {
		g.GinkgoHelper()

		return createScyllaDBMonitoring(ctx, f, "monitoring", "non-existent", func(sm *scyllav1alpha1.ScyllaDBMonitoring) {
			sm.Spec.Type = pointer.Ptr(scyllav1alpha1.ScyllaDBMonitoringTypePlatform)
			sm.Spec.Components.Prometheus.Mode = scyllav1alpha1.PrometheusModeManaged
			sm.Spec.ImagePullSecrets = imagePullSecrets
		})
	}

	// getGrafanaPodSelector returns the Pod selector of the Grafana Deployment. It waits for the Deployment to be
	// created.
	getGrafanaPodSelector := func(ctx context.Context, sm *scyllav1alpha1.ScyllaDBMonitoring) labels.Selector {
		g.GinkgoHelper()

		var selector labels.Selector
		o.Eventually(func(eg o.Gomega) {
			deployment, err := f.KubeClient().AppsV1().Deployments(f.Namespace()).Get(ctx, naming.GrafanaName(sm.Name), metav1.GetOptions{})
			eg.Expect(err).NotTo(o.HaveOccurred())

			selector, err = metav1.LabelSelectorAsSelector(deployment.Spec.Selector)
			eg.Expect(err).NotTo(o.HaveOccurred())
		}).WithTimeout(utils.SyncTimeout).WithContext(ctx).Should(o.Succeed())

		return selector
	}

	// getManagedPrometheusPods returns the Pods of the StatefulSet prometheus-operator runs for the managed Prometheus.
	getManagedPrometheusPods := func(ctx context.Context, sm *scyllav1alpha1.ScyllaDBMonitoring) []*corev1.Pod {
		g.GinkgoHelper()

		prometheuses, err := f.PrometheusOperatorAdminClient().MonitoringV1().Prometheuses(f.Namespace()).List(ctx, metav1.ListOptions{
			LabelSelector: labels.SelectorFromSet(labels.Set{
				naming.ScyllaDBMonitoringNameLabel: sm.Name,
			}).String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(prometheuses.Items).To(o.HaveLen(1))
		prometheus := &prometheuses.Items[0]

		statefulSets, err := f.KubeClient().AppsV1().StatefulSets(f.Namespace()).List(ctx, metav1.ListOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		var pods []*corev1.Pod
		for i := range statefulSets.Items {
			sts := &statefulSets.Items[i]
			if !metav1.IsControlledBy(sts, prometheus) {
				continue
			}

			stsPods, err := utils.GetPodsForStatefulSet(ctx, f.KubeClient().CoreV1(), sts)
			o.Expect(err).NotTo(o.HaveOccurred())
			pods = slices.AppendSeq(pods, maps.Values(stsPods))
		}

		return pods
	}

	// verifyPodsUseImagePullSecret verifies that the Grafana and Prometheus Pods use the pull secret and pull all
	// their images from the private registry.
	verifyPodsUseImagePullSecret := func(ctx context.Context, sm *scyllav1alpha1.ScyllaDBMonitoring, secretName string) {
		g.GinkgoHelper()

		framework.By("Listing Grafana Pods")
		grafanaPodList, err := f.KubeClient().CoreV1().Pods(f.Namespace()).List(ctx, metav1.ListOptions{
			LabelSelector: getGrafanaPodSelector(ctx, sm).String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		grafanaPods := make([]*corev1.Pod, 0, len(grafanaPodList.Items))
		for i := range grafanaPodList.Items {
			pod := &grafanaPodList.Items[i]
			// Pods of a replaced ReplicaSet, which don't have the secrets, can still be terminating.
			if pod.DeletionTimestamp != nil {
				continue
			}
			grafanaPods = append(grafanaPods, pod)
		}

		framework.By("Listing Prometheus Pods")
		prometheusPods := getManagedPrometheusPods(ctx, sm)

		for _, component := range []struct {
			name string
			pods []*corev1.Pod
		}{
			{
				name: "Grafana",
				pods: grafanaPods,
			},
			{
				name: "Prometheus",
				pods: prometheusPods,
			},
		} {
			framework.By("Verifying %s Pods use the image pull secrets and images from the private registry", component.name)
			o.Expect(component.pods).NotTo(o.BeEmpty())
			for _, pod := range component.pods {
				o.Expect(pod.Spec.ImagePullSecrets).To(o.Equal([]corev1.LocalObjectReference{
					{
						Name: secretName,
					},
				}))
				utils.ExpectImagesInPrivateRegistry(utils.PodImages(pod)...)
			}
		}
	}

	g.It("should roll out Grafana and managed Prometheus pulling all images using its image pull secrets", func(ctx g.SpecContext) {
		framework.By("Creating a pull Secret for the private registry")
		secret, err := utils.CreatePrivateRegistryPullSecret(ctx, f.KubeClient().CoreV1().Secrets(f.Namespace()))
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Creating a ScyllaDBMonitoring with managed Prometheus and image pull secrets")
		sm := createManagedScyllaDBMonitoring(ctx, []scyllav1alpha1.LocalObjectReference{
			{
				Name: secret.Name,
			},
		})

		framework.By("Waiting for the ScyllaDBMonitoring to roll out")
		awaitScyllaDBMonitoringRollout(ctx, f, sm)

		verifyPodsUseImagePullSecret(ctx, sm, secret.Name)
	})

	g.It("should recover from failing to pull images once image pull secrets are added", func(ctx g.SpecContext) {
		framework.By("Creating a ScyllaDBMonitoring with managed Prometheus and without image pull secrets")
		sm := createManagedScyllaDBMonitoring(ctx, nil)

		framework.By("Waiting for a Grafana Pod to fail pulling its image for lack of credentials")
		pullCtx, pullCtxCancel := context.WithTimeout(ctx, utils.SyncTimeout)
		defer pullCtxCancel()
		_, err := utils.WaitForPodImagePullFailure(
			pullCtx,
			f.KubeClient().CoreV1().Pods(f.Namespace()),
			getGrafanaPodSelector(ctx, sm),
			"authorization failed",
		)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Creating a pull Secret for the private registry")
		secret, err := utils.CreatePrivateRegistryPullSecret(ctx, f.KubeClient().CoreV1().Secrets(f.Namespace()))
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Adding the image pull secrets to the ScyllaDBMonitoring")
		patch, err := json.Marshal(map[string]any{
			"spec": map[string]any{
				"imagePullSecrets": []scyllav1alpha1.LocalObjectReference{
					{
						Name: secret.Name,
					},
				},
			},
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		sm, err = f.ScyllaClient().ScyllaV1alpha1().ScyllaDBMonitorings(f.Namespace()).Patch(ctx, sm.Name, types.MergePatchType, patch, metav1.PatchOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Waiting for the ScyllaDBMonitoring to roll out")
		awaitScyllaDBMonitoringRollout(ctx, f, sm)

		verifyPodsUseImagePullSecret(ctx, sm, secret.Name)
	})
})
