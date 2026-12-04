// Copyright (C) 2025 ScyllaDB

package controllerhelpers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/scylladb/scylla-manager/v3/pkg/managerclient"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/naming"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	apimachineryutilrand "k8s.io/apimachinery/pkg/util/rand"
	corev1listers "k8s.io/client-go/listers/core/v1"
)

var httpDefaultTransport = http.DefaultTransport.(*http.Transport).Clone()

func GetScyllaDBManagerClient(_ context.Context, _ *scyllav1alpha1.ScyllaDBManagerClusterRegistration, globalScyllaDBManagerNamespace string) (*managerclient.Client, error) {
	url := fmt.Sprintf("http://%s.%s.svc/api/v1", naming.ScyllaManagerServiceName, globalScyllaDBManagerNamespace)
	managerClient, err := managerclient.NewClient(url, func(httpClient *http.Client) {
		httpClient.Transport = httpDefaultTransport
		// Limit manager calls by default to a higher bound.
		// Individual calls can still be further limited using context.
		// Manager is prone to extremely long calls because it (unfortunately) retries errors internally.
		httpClient.Timeout = 15 * time.Second
	})
	if err != nil {
		return nil, fmt.Errorf("can't build manager client: %w", err)
	}

	return &managerClient, nil
}

// IsGlobalScyllaDBManagerDeployed reports whether the global ScyllaDB Manager instance is deployed in the namespace,
// that is whether the namespace and the ScyllaDB Manager Service the operator's client connects to both exist and
// aren't being deleted. The namespace alone isn't enough: it can be shared with other components, or kept after
// ScyllaDB Manager is uninstalled.
func IsGlobalScyllaDBManagerDeployed(namespaceLister corev1listers.NamespaceLister, serviceLister corev1listers.ServiceLister, namespace string) (bool, error) {
	ns, err := namespaceLister.Get(namespace)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("can't get namespace %q: %w", namespace, err)
	}
	if ns.DeletionTimestamp != nil {
		return false, nil
	}

	svc, err := serviceLister.Services(namespace).Get(naming.ScyllaManagerServiceName)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("can't get Service %q: %w", naming.ManualRef(namespace, naming.ScyllaManagerServiceName), err)
	}

	return svc.DeletionTimestamp == nil, nil
}

// IsGlobalScyllaDBManagerObject reports whether the Namespace or Service is the one IsGlobalScyllaDBManagerDeployed
// looks at.
func IsGlobalScyllaDBManagerObject(obj metav1.Object, namespace string) bool {
	if obj.GetNamespace() == "" {
		return obj.GetName() == namespace
	}

	return obj.GetNamespace() == namespace && obj.GetName() == naming.ScyllaManagerServiceName
}

func IsManagedByGlobalScyllaDBManagerInstance(smcr *scyllav1alpha1.ScyllaDBManagerClusterRegistration) bool {
	return naming.GlobalScyllaDBManagerClusterRegistrationSelector().Matches(labels.Set(smcr.GetLabels()))
}

const (
	authTokenSize = 128
)

func newScyllaDBManagerAuthToken() string {
	return apimachineryutilrand.String(authTokenSize)
}

// GetScyllaDBManagerAgentAuthToken retrieves the ScyllaDB Manager agent auth token.
// It greedily gets the auth tokens from the provided functions, returning on the first non-empty result.
// If no auth token is provided by any of the sources, a new auth token is generated.
func GetScyllaDBManagerAgentAuthToken(
	getAuthTokens ...func() ([]metav1.Condition, string, error),
) ([]metav1.Condition, string, error) {
	return getScyllaDBManagerAgentAuthToken(
		newScyllaDBManagerAuthToken,
		getAuthTokens...,
	)
}

func getScyllaDBManagerAgentAuthToken(
	generateAuthToken func() string,
	getAuthTokens ...func() ([]metav1.Condition, string, error),
) ([]metav1.Condition, string, error) {
	var progressingConditions []metav1.Condition
	var authToken string
	var err error

	for _, getAuthToken := range getAuthTokens {
		progressingConditions, authToken, err = getAuthToken()
		if err != nil {
			return progressingConditions, "", fmt.Errorf("can't get ScyllaDB Manager agent auth token: %w", err)
		}
		if len(progressingConditions) > 0 || len(authToken) > 0 {
			// If any of the sources provide a non-empty auth token or progressing conditions, return early.
			return progressingConditions, authToken, nil
		}
	}

	// Generate a new auth token if no source provided one.
	authToken = generateAuthToken()
	return progressingConditions, authToken, nil
}
