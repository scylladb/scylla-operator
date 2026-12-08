// Copyright (C) 2026 ScyllaDB

package utils

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/test/e2e/framework"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	apimachineryutilwait "k8s.io/apimachinery/pkg/util/wait"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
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
