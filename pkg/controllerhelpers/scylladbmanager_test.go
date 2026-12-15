// Copyright (C) 2025 ScyllaDB

package controllerhelpers

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/scylladb/scylla-operator/pkg/naming"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1listers "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
)

func Test_getScyllaDBManagerAgentAuthToken(t *testing.T) {
	t.Parallel()

	const mockGeneratedAuthToken = "mock-auth-token"
	newMockGeneratedAuthToken := func() string {
		return mockGeneratedAuthToken
	}

	tt := []struct {
		name                          string
		getAuthTokens                 []func() ([]metav1.Condition, string, error)
		expectedProgressingConditions []metav1.Condition
		expected                      string
		expectedErr                   error
	}{
		{
			name:                          "no auth token sources",
			expectedProgressingConditions: nil,
			expected:                      mockGeneratedAuthToken,
			expectedErr:                   nil,
		},
		{
			name: "single auth token source returns empty auth token",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
			},
			expectedProgressingConditions: nil,
			expected:                      mockGeneratedAuthToken,
		},
		{
			name: "multiple auth token sources return empty auth token",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
			},
			expectedProgressingConditions: nil,
			expected:                      mockGeneratedAuthToken,
			expectedErr:                   nil,
		},
		{
			name: "first auth token source returns non-empty auth token and takes precedence",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "first-auth-token", nil
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "", fmt.Errorf("second auth token source should not be called")
				},
			},
			expectedProgressingConditions: nil,
			expected:                      "first-auth-token",
			expectedErr:                   nil,
		},
		{
			name: "first auth token source returns progressing conditions",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return []metav1.Condition{
						{
							Type:               "SecretControllerProgressing",
							Status:             metav1.ConditionTrue,
							Reason:             "WaitingForSecret",
							Message:            `Waiting for Secret "test/first" to exist.`,
							ObservedGeneration: 1,
						},
					}, "", nil
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "second-auth-token", nil
				},
			},
			expectedProgressingConditions: []metav1.Condition{
				{
					Type:               "SecretControllerProgressing",
					Status:             metav1.ConditionTrue,
					Reason:             "WaitingForSecret",
					Message:            `Waiting for Secret "test/first" to exist.`,
					ObservedGeneration: 1,
				},
			},
			expected:    "",
			expectedErr: nil,
		},
		{
			name: "first auth token source returns error",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", fmt.Errorf("first auth token source error")
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "second-auth-token", nil
				},
			},
			expectedProgressingConditions: nil,
			expected:                      "",
			expectedErr:                   fmt.Errorf("can't get ScyllaDB Manager agent auth token: %w", fmt.Errorf("first auth token source error")),
		},
		{
			name: "first auth token source returns empty auth token, second auth token source returns non-empty auth token",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "second-auth-token", nil
				},
			},
			expectedProgressingConditions: nil,
			expected:                      "second-auth-token",
			expectedErr:                   nil,
		},
		{
			name: "first auth token source returns empty auth token, second auth token source returns progressing conditions",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
				func() ([]metav1.Condition, string, error) {
					return []metav1.Condition{
						{
							Type:               "SecretControllerProgressing",
							Status:             metav1.ConditionTrue,
							Reason:             "WaitingForSecret",
							Message:            `Waiting for Secret "test/second" to exist.`,
							ObservedGeneration: 1,
						},
					}, "", nil
				},
			},
			expectedProgressingConditions: []metav1.Condition{
				{
					Type:               "SecretControllerProgressing",
					Status:             metav1.ConditionTrue,
					Reason:             "WaitingForSecret",
					Message:            `Waiting for Secret "test/second" to exist.`,
					ObservedGeneration: 1,
				},
			},
			expected:    "",
			expectedErr: nil,
		},
		{
			name: "first auth token source returns empty auth token, second auth token source returns error",
			getAuthTokens: []func() ([]metav1.Condition, string, error){
				func() ([]metav1.Condition, string, error) {
					return nil, "", nil
				},
				func() ([]metav1.Condition, string, error) {
					return nil, "", fmt.Errorf("second auth token source error")
				},
			},
			expectedProgressingConditions: nil,
			expected:                      "",
			expectedErr:                   fmt.Errorf("can't get ScyllaDB Manager agent auth token: %w", fmt.Errorf("second auth token source error")),
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			progressingConditions, got, err := getScyllaDBManagerAgentAuthToken(
				newMockGeneratedAuthToken,
				tc.getAuthTokens...,
			)

			if !reflect.DeepEqual(err, tc.expectedErr) {
				t.Fatalf("expected and got errors differ:\n%s\n", cmp.Diff(tc.expectedErr, err, cmpopts.EquateErrors()))
			}

			if !equality.Semantic.DeepEqual(progressingConditions, tc.expectedProgressingConditions) {
				t.Errorf("expected and got progressing conditions differ:\n%s\n", cmp.Diff(tc.expectedProgressingConditions, progressingConditions))
			}

			if got != tc.expected {
				t.Errorf("expected auth token: %q, got %q", tc.expected, got)
			}
		})
	}
}

func TestIsGlobalScyllaDBManagerServicePresent(t *testing.T) {
	t.Parallel()

	newService := func(namespace, name string) *corev1.Service {
		return &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: namespace,
				Name:      name,
			},
		}
	}

	tt := []struct {
		name                           string
		services                       []*corev1.Service
		globalScyllaDBManagerNamespace string
		expected                       bool
	}{
		{
			name:                           "no Service",
			services:                       nil,
			globalScyllaDBManagerNamespace: "scylla-manager",
			expected:                       false,
		},
		{
			name: "only other Services in the ScyllaDB Manager namespace and a ScyllaDB Manager Service in another namespace",
			services: []*corev1.Service{
				newService("scylla-manager", "scylla-manager-cluster-client"),
				newService("scylla-operator", naming.ScyllaManagerServiceName),
			},
			globalScyllaDBManagerNamespace: "scylla-manager",
			expected:                       false,
		},
		{
			name: "ScyllaDB Manager Service being deleted",
			services: []*corev1.Service{
				func() *corev1.Service {
					svc := newService("scylla-manager", naming.ScyllaManagerServiceName)
					svc.DeletionTimestamp = new(metav1.Now())
					return svc
				}(),
			},
			globalScyllaDBManagerNamespace: "scylla-manager",
			expected:                       false,
		},
		{
			name: "ScyllaDB Manager Service",
			services: []*corev1.Service{
				newService("scylla-manager", naming.ScyllaManagerServiceName),
			},
			globalScyllaDBManagerNamespace: "scylla-manager",
			expected:                       true,
		},
		{
			name: "ScyllaDB Manager Service in the default namespace when the operator expects another one",
			services: []*corev1.Service{
				newService("scylla-manager", naming.ScyllaManagerServiceName),
			},
			globalScyllaDBManagerNamespace: "my-scylla-manager",
			expected:                       false,
		},
		{
			name: "ScyllaDB Manager Service in the namespace the operator expects",
			services: []*corev1.Service{
				newService("my-scylla-manager", naming.ScyllaManagerServiceName),
			},
			globalScyllaDBManagerNamespace: "my-scylla-manager",
			expected:                       true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			indexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
			for _, svc := range tc.services {
				err := indexer.Add(svc)
				if err != nil {
					t.Fatal(err)
				}
			}

			got, err := IsGlobalScyllaDBManagerServicePresent(corev1listers.NewServiceLister(indexer), tc.globalScyllaDBManagerNamespace)
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if got != tc.expected {
				t.Errorf("expected %t, got %t", tc.expected, got)
			}

		})
	}
}

func TestIsGlobalScyllaDBManagerService(t *testing.T) {
	t.Parallel()

	tt := []struct {
		name                           string
		service                        *corev1.Service
		globalScyllaDBManagerNamespace string
		expected                       bool
	}{
		{
			name: "ScyllaDB Manager Service in the given namespace",
			service: &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{Namespace: "my-scylla-manager", Name: "scylla-manager"},
			},
			globalScyllaDBManagerNamespace: "my-scylla-manager",
			expected:                       true,
		},
		{
			name: "ScyllaDB Manager Service in another namespace",
			service: &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{Namespace: "scylla-manager", Name: "scylla-manager"},
			},
			globalScyllaDBManagerNamespace: "my-scylla-manager",
			expected:                       false,
		},
		{
			name: "other Service in the given namespace",
			service: &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{Namespace: "my-scylla-manager", Name: "scylla-manager-cluster-client"},
			},
			globalScyllaDBManagerNamespace: "my-scylla-manager",
			expected:                       false,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := IsGlobalScyllaDBManagerService(tc.service, tc.globalScyllaDBManagerNamespace)
			if got != tc.expected {
				t.Errorf("expected %t, got %t", tc.expected, got)
			}
		})
	}
}
