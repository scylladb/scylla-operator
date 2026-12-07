// Copyright (C) 2026 ScyllaDB

package utils

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	apimachineryutilwait "k8s.io/apimachinery/pkg/util/wait"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/klog/v2"
)

// imagePullFailureReasons are the reasons of a waiting container that can't pull its image.
var imagePullFailureReasons = []string{
	"ErrImagePull",
	"ImagePullBackOff",
	"InvalidImageName",
}

// CreatePrivateRegistryPullSecret creates a pull Secret with the credentials for the private registry.
func CreatePrivateRegistryPullSecret(ctx context.Context, client corev1client.SecretInterface) (*corev1.Secret, error) {
	if framework.TestContext.PrivateRegistry == nil {
		return nil, fmt.Errorf("private registry credentials aren't configured")
	}

	return client.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "private-registry",
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{
			corev1.DockerConfigJsonKey: framework.TestContext.PrivateRegistry.DockerConfigJSON,
		},
	}, metav1.CreateOptions{})
}

// WaitForPodsToPullImages waits until there are expectedPods Pods matching the selector and every container of each
// has its image pulled. The Pods don't have to become ready. It fails as soon as a container can't pull its image.
func WaitForPodsToPullImages(ctx context.Context, client corev1client.PodInterface, selector labels.Selector, expectedPods int) ([]*corev1.Pod, error) {
	var pods []*corev1.Pod
	err := apimachineryutilwait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		podList, err := client.List(ctx, metav1.ListOptions{
			LabelSelector: selector.String(),
		})
		if err != nil {
			return false, fmt.Errorf("can't list Pods: %w", err)
		}

		if len(podList.Items) != expectedPods {
			framework.Infof("Waiting for %d Pods matching %q, found %d", expectedPods, selector.String(), len(podList.Items))
			return false, nil
		}

		pods = make([]*corev1.Pod, 0, len(podList.Items))
		allPulled := true
		for i := range podList.Items {
			pod := &podList.Items[i]
			pods = append(pods, pod)

			pulled, err := podImagesPulled(pod)
			if err != nil {
				return false, err
			}
			if !pulled {
				allPulled = false
			}
		}

		return allPulled, nil
	})
	if err != nil {
		return nil, err
	}

	return pods, nil
}

// podImagesPulled returns whether all containers of the Pod have their images pulled, and an error if a container
// can't pull its image.
func podImagesPulled(pod *corev1.Pod) (bool, error) {
	containerStatuses := map[string]corev1.ContainerStatus{}
	for _, cs := range slices.Concat(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses) {
		containerStatuses[cs.Name] = cs
	}

	pulled := true
	for _, c := range slices.Concat(pod.Spec.InitContainers, pod.Spec.Containers) {
		cs, ok := containerStatuses[c.Name]
		if ok && cs.State.Waiting != nil && slices.Contains(imagePullFailureReasons, cs.State.Waiting.Reason) {
			return false, fmt.Errorf("container %q of Pod %q can't pull image %q: %s: %s", c.Name, naming.ObjRef(pod), c.Image, cs.State.Waiting.Reason, cs.State.Waiting.Message)
		}

		// The image ID is only set once the image is pulled and the container is created.
		if !ok || len(cs.ImageID) == 0 {
			klog.V(4).InfoS("Waiting for container image to be pulled", "Pod", klog.KObj(pod), "Container", c.Name, "Image", c.Image)
			pulled = false
		}
	}

	return pulled, nil
}

// WaitForPodImagePullFailure waits until a container of a Pod matching the selector fails to pull its image with a
// message containing messageSubstring, and returns the status of that container.
func WaitForPodImagePullFailure(ctx context.Context, client corev1client.PodInterface, selector labels.Selector, messageSubstring string) (*corev1.ContainerStatus, error) {
	var failed *corev1.ContainerStatus
	err := apimachineryutilwait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		podList, err := client.List(ctx, metav1.ListOptions{
			LabelSelector: selector.String(),
		})
		if err != nil {
			return false, fmt.Errorf("can't list Pods: %w", err)
		}

		for _, pod := range podList.Items {
			for _, cs := range slices.Concat(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses) {
				if cs.State.Waiting == nil || !slices.Contains(imagePullFailureReasons, cs.State.Waiting.Reason) {
					continue
				}

				framework.Infof("Container %q of Pod %q is waiting with %s: %s", cs.Name, naming.ObjRef(&pod), cs.State.Waiting.Reason, cs.State.Waiting.Message)
				if strings.Contains(cs.State.Waiting.Message, messageSubstring) {
					failed = &cs
					return true, nil
				}
			}
		}

		return false, nil
	})
	if err != nil {
		return nil, err
	}

	return failed, nil
}

// PodImages returns the images of all init and regular containers of the Pod.
func PodImages(pod *corev1.Pod) []string {
	var images []string
	for _, c := range slices.Concat(pod.Spec.InitContainers, pod.Spec.Containers) {
		images = append(images, c.Image)
	}
	return images
}

// ExpectImagesInPrivateRegistry fails unless every image is in the private registry. An image from anywhere else
// could be pulled without the pull secrets.
func ExpectImagesInPrivateRegistry(images ...string) {
	g.GinkgoHelper()

	o.Expect(framework.TestContext.PrivateRegistry).NotTo(o.BeNil(), "private registry credentials aren't configured")
	prefix := fmt.Sprintf("%s/", framework.TestContext.PrivateRegistry.Host)
	for _, image := range images {
		o.Expect(strings.HasPrefix(image, prefix)).To(o.BeTrue(), "image %q isn't in the private registry %q", image, framework.TestContext.PrivateRegistry.Host)
	}
}
