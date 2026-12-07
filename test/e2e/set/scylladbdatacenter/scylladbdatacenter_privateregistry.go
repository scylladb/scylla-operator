// Copyright (C) 2026 ScyllaDB

package scylladbdatacenter

import (
	"context"
	"fmt"
	"slices"
	"strings"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	"github.com/scylladb/scylla-operator/test/e2e/utils"
	utilsv1alpha1 "github.com/scylladb/scylla-operator/test/e2e/utils/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

// These specs expect the operator and every image it runs to be installed from a private registry that requires
// credentials, and the nodes to have none. A Pod can then only pull its images with the pull secrets it's given.
var _ = g.Describe("ScyllaDBDatacenter with a private registry", framework.SuiteKindPrivateRegistry, func() {
	var f *framework.Framework

	g.BeforeEach(func(ctx context.Context) {
		f = framework.NewFramework(ctx, "scylladbdatacenter")
	})

	// createScyllaDBDatacenter creates a ScyllaDBDatacenter that pulls its images from the private registry, with the
	// given image pull secrets.
	createScyllaDBDatacenter := func(ctx context.Context, imagePullSecrets []corev1.LocalObjectReference) *scyllav1alpha1.ScyllaDBDatacenter {
		g.GinkgoHelper()

		sdc := f.GetDefaultScyllaDBDatacenter()
		sdc.Spec.ImagePullSecrets = imagePullSecrets
		expectImagesInPrivateRegistry(sdc.Spec.ScyllaDB.Image, *sdc.Spec.ScyllaDBManagerAgent.Image)

		sdc, err := f.ScyllaClient().ScyllaV1alpha1().ScyllaDBDatacenters(f.Namespace()).Create(ctx, sdc, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		return sdc
	}

	createPullSecret := func(ctx context.Context) []corev1.LocalObjectReference {
		g.GinkgoHelper()

		framework.By("Creating a pull Secret for the private registry")
		secret, err := utils.CreatePrivateRegistryPullSecret(ctx, f.KubeClient().CoreV1().Secrets(f.Namespace()))
		o.Expect(err).NotTo(o.HaveOccurred())

		return []corev1.LocalObjectReference{
			{
				Name: secret.Name,
			},
		}
	}

	g.It("should roll out pulling all images using its image pull secrets", func(ctx g.SpecContext) {
		imagePullSecrets := createPullSecret(ctx)

		framework.By("Creating a ScyllaDBDatacenter with image pull secrets")
		sdc := createScyllaDBDatacenter(ctx, imagePullSecrets)

		framework.By("Waiting for the ScyllaDBDatacenter to roll out")
		rolloutCtx, rolloutCtxCancel := utilsv1alpha1.ContextForRollout(ctx, sdc)
		defer rolloutCtxCancel()
		sdc, err := controllerhelpers.WaitForScyllaDBDatacenterState(rolloutCtx, f.ScyllaClient().ScyllaV1alpha1().ScyllaDBDatacenters(f.Namespace()), sdc.Name, controllerhelpers.WaitForStateOptions{}, utilsv1alpha1.IsScyllaDBDatacenterRolledOut)
		o.Expect(err).NotTo(o.HaveOccurred())

		framework.By("Verifying ScyllaDB Pods use the image pull secrets and images from the private registry")
		pods, err := f.KubeClient().CoreV1().Pods(f.Namespace()).List(ctx, metav1.ListOptions{
			LabelSelector: labels.SelectorFromSet(naming.ScyllaDBNodePodsSelectorLabels(sdc)).String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(pods.Items).To(o.HaveLen(int(utilsv1alpha1.GetNodeCount(sdc))))
		for i := range pods.Items {
			pod := &pods.Items[i]
			o.Expect(pod.Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets))
			expectImagesInPrivateRegistry(podImages(pod)...)
		}

		framework.By("Verifying every node has been cleaned up")
		memberServices, err := f.KubeClient().CoreV1().Services(f.Namespace()).List(ctx, metav1.ListOptions{
			LabelSelector: labels.SelectorFromSet(map[string]string{
				naming.ClusterNameLabel:       sdc.Name,
				naming.ScyllaServiceTypeLabel: string(naming.ScyllaServiceTypeMember),
			}).String(),
		})
		o.Expect(err).NotTo(o.HaveOccurred())
		o.Expect(memberServices.Items).To(o.HaveLen(int(utilsv1alpha1.GetNodeCount(sdc))))
		for _, svc := range memberServices.Items {
			o.Expect(svc.Annotations).To(o.HaveKeyWithValue(naming.LastCleanedUpTokenRingHashAnnotation, svc.Annotations[naming.CurrentTokenRingHashAnnotation]))
			o.Expect(svc.Annotations[naming.LastCleanedUpTokenRingHashAnnotation]).NotTo(o.Equal(naming.LastCleanedUpTokenRingHashAnnotationValueNeverCleanedUp))
		}
	})

	g.It("should fail to pull images of ScyllaDB Pods without image pull secrets", func(ctx g.SpecContext) {
		framework.By("Creating a ScyllaDBDatacenter without image pull secrets")
		sdc := createScyllaDBDatacenter(ctx, nil)

		framework.By("Waiting for a ScyllaDB Pod to fail pulling its image for lack of credentials")
		pullCtx, pullCtxCancel := utilsv1alpha1.ContextForRollout(ctx, sdc)
		defer pullCtxCancel()
		_, err := utils.WaitForPodImagePullFailure(
			pullCtx,
			f.KubeClient().CoreV1().Pods(f.Namespace()),
			labels.SelectorFromSet(naming.ScyllaDBNodePodsSelectorLabels(sdc)),
			"authorization failed",
		)
		o.Expect(err).NotTo(o.HaveOccurred())
	})
})

// podImages returns the images of all containers of the Pod.
func podImages(pod *corev1.Pod) []string {
	var images []string
	for _, c := range slices.Concat(pod.Spec.InitContainers, pod.Spec.Containers) {
		images = append(images, c.Image)
	}
	return images
}

// expectImagesInPrivateRegistry fails unless every image is in the private registry. An image from anywhere else
// could be pulled without the pull secrets.
func expectImagesInPrivateRegistry(images ...string) {
	g.GinkgoHelper()

	o.Expect(framework.TestContext.PrivateRegistry).NotTo(o.BeNil(), "private registry credentials aren't configured")
	prefix := fmt.Sprintf("%s/", framework.TestContext.PrivateRegistry.Host)
	for _, image := range images {
		o.Expect(strings.HasPrefix(image, prefix)).To(o.BeTrue(), "image %q isn't in the private registry %q", image, framework.TestContext.PrivateRegistry.Host)
	}
}
