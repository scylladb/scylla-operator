// Copyright (C) 2025 ScyllaDB

package scylladbmanagerclusterregistration

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/scylladb/scylla-manager/v3/pkg/managerclient"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	scyllav1alpha1listers "github.com/scylladb/scylla-operator/pkg/client/scylla/listers/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/kubeinterfaces"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/pointer"
	"github.com/scylladb/scylla-operator/pkg/scheme"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	corev1listers "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"
)

func Test_scyllaDBManagerClusterName(t *testing.T) {
	tt := []struct {
		name     string
		smcr     *scyllav1alpha1.ScyllaDBManagerClusterRegistration
		expected string
	}{
		{
			name: "basic",
			smcr: &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "basic",
					Namespace: "scylla",
				},
				Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
					ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
						Name: "basic",
						Kind: "ScyllaDBDatacenter",
					},
				},
			},
			expected: "ScyllaDBDatacenter/basic",
		},
		{
			name: "name-override annotation, no global manager label",
			smcr: &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "basic",
					Namespace: "scylla",
					Annotations: map[string]string{
						"internal.scylla-operator.scylladb.com/scylladb-manager-cluster-name-override": "scylla/scylla",
					},
				},
				Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
					ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
						Name: "basic",
						Kind: "ScyllaDBDatacenter",
					},
				},
			},
			expected: "scylla/scylla",
		},
		{
			name: "no name-override annotation, global manager label",
			smcr: &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "basic",
					Namespace: "scylla",
					Labels: map[string]string{
						"internal.scylla-operator.scylladb.com/global-scylladb-manager": "true",
					},
				},
				Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
					ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
						Name: "basic",
						Kind: "ScyllaDBDatacenter",
					},
				},
			},
			expected: "scylla/ScyllaDBDatacenter/basic",
		},
		{
			name: "name-override annotation, global manager label",
			smcr: &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "basic",
					Namespace: "scylla",
					Annotations: map[string]string{
						"internal.scylla-operator.scylladb.com/scylladb-manager-cluster-name-override": "scylla/scylla",
					},
					Labels: map[string]string{
						"internal.scylla-operator.scylladb.com/global-scylladb-manager": "true",
					},
				},
				Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
					ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
						Name: "basic",
						Kind: "ScyllaDBDatacenter",
					},
				},
			},
			expected: "scylla/scylla",
		},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := scyllaDBManagerClusterName(tc.smcr)
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected and got ScyllaDB Manager clusters differ:\n%s\n", cmp.Diff(tc.expected, got))
			}
		})
	}
}

func Test_makeRequiredScyllaDBManagerCluster(t *testing.T) {
	t.Parallel()

	tt := []struct {
		testName      string
		name          string
		ownerUID      string
		host          string
		authToken     string
		cqlConnection cqlConnection
		expected      *managerclient.Cluster
		expectedErr   error
	}{
		{
			testName:      "basic",
			name:          "basic",
			ownerUID:      "uid",
			host:          "host",
			authToken:     "token",
			cqlConnection: cqlConnection{},
			expected: &managerclient.Cluster{
				AuthToken:              "token",
				ForceNonSslSessionPort: true,
				ForceTLSDisabled:       true,
				Host:                   "host",
				ID:                     "",
				Labels: map[string]string{
					"scylla-operator.scylladb.com/managed-hash": "SIOKM/7S4jFXpvNzOMLtDIvUqkRMUcGrB9di8k++vHum+7KQ01UGydXSjYeu0mjXxbQSk0ZpDWFsUaeq2DYR8g==",
					"scylla-operator.scylladb.com/owner-uid":    "uid",
				},
				Name:            "basic",
				Password:        "",
				Port:            0,
				SslUserCertFile: nil,
				SslUserKeyFile:  nil,
				Username:        "",
				WithoutRepair:   true,
			},
			expectedErr: nil,
		},
		{
			testName:  "CQL credentials without a client certificate keep TLS disabled",
			name:      "basic",
			ownerUID:  "uid",
			host:      "host",
			authToken: "token",
			cqlConnection: cqlConnection{
				username: "manager",
				password: "password",
			},
			expected: &managerclient.Cluster{
				AuthToken:              "token",
				ForceNonSslSessionPort: true,
				ForceTLSDisabled:       true,
				Host:                   "host",
				ID:                     "",
				Labels: map[string]string{
					"scylla-operator.scylladb.com/managed-hash": "K5DGM84Ur+p8Ty1FEs89MoLEr2+uTJ66Flz+0llh21FI3Yuk/4TEmCHaSlpwOyAB3JSmh2j3nRn0Kp/30hvZPg==",
					"scylla-operator.scylladb.com/owner-uid":    "uid",
				},
				Name:            "basic",
				Password:        "password",
				Port:            0,
				SslUserCertFile: nil,
				SslUserKeyFile:  nil,
				Username:        "manager",
				WithoutRepair:   true,
			},
			expectedErr: nil,
		},
		{
			testName:  "rotated CQL password changes the managed hash",
			name:      "basic",
			ownerUID:  "uid",
			host:      "host",
			authToken: "token",
			cqlConnection: cqlConnection{
				username: "manager",
				password: "rotated-password",
			},
			expected: &managerclient.Cluster{
				AuthToken:              "token",
				ForceNonSslSessionPort: true,
				ForceTLSDisabled:       true,
				Host:                   "host",
				ID:                     "",
				Labels: map[string]string{
					"scylla-operator.scylladb.com/managed-hash": "+9Lk3DrOkWBF2Vj6O/QqLB0WT/R1lyKViSCv9JuD457O8LQlLwBc7cTrMFJQDSSJ+r/I4WXd9HFy/lF1Vp5hgQ==",
					"scylla-operator.scylladb.com/owner-uid":    "uid",
				},
				Name:            "basic",
				Password:        "rotated-password",
				Port:            0,
				SslUserCertFile: nil,
				SslUserKeyFile:  nil,
				Username:        "manager",
				WithoutRepair:   true,
			},
			expectedErr: nil,
		},
		{
			testName:  "CQL credentials with a client certificate enable TLS",
			name:      "basic",
			ownerUID:  "uid",
			host:      "host",
			authToken: "token",
			cqlConnection: cqlConnection{
				username:          "manager",
				password:          "password",
				clientCertificate: []byte("certificate"),
				clientKey:         []byte("key"),
			},
			expected: &managerclient.Cluster{
				AuthToken:              "token",
				ForceNonSslSessionPort: false,
				ForceTLSDisabled:       false,
				Host:                   "host",
				ID:                     "",
				Labels: map[string]string{
					"scylla-operator.scylladb.com/managed-hash": "WEnKMipr2DEN3sKOs6abm4x+qH8QFndWpS3YYk5G1zUff0PYiclbQteE+ndy5QH9PuG/KEyb1DdKWm27QZwH3w==",
					"scylla-operator.scylladb.com/owner-uid":    "uid",
				},
				Name:            "basic",
				Password:        "password",
				Port:            0,
				SslUserCertFile: []byte("certificate"),
				SslUserKeyFile:  []byte("key"),
				Username:        "manager",
				WithoutRepair:   true,
			},
			expectedErr: nil,
		},
	}

	for _, tc := range tt {
		t.Run(tc.testName, func(t *testing.T) {
			t.Parallel()

			got, err := makeRequiredScyllaDBManagerCluster(tc.name, tc.ownerUID, tc.host, tc.authToken, tc.cqlConnection)
			if !reflect.DeepEqual(err, tc.expectedErr) {
				t.Fatalf("expected and got errors differ:\n%s\n", cmp.Diff(tc.expectedErr, err))
			}

			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected and got ScyllaDB Manager clusters differ:\n%s\n", cmp.Diff(tc.expected, got))
			}
		})
	}
}

func Test_getCQLConnection(t *testing.T) {
	t.Parallel()

	newSecret := func(name string, data map[string][]byte) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "scylla",
			},
			Data: data,
		}
	}

	credentialsSecret := newSecret("manager-cql-credentials", map[string][]byte{
		"username": []byte("secret-username"),
		"password": []byte("secret-password"),
	})
	clientTLSKeyPairSecret := newSecret("basic-local-user-admin", map[string][]byte{
		"tls.crt": []byte("secret-certificate"),
		"tls.key": []byte("secret-key"),
	})

	secretValues := []string{"secret-username", "secret-password", "secret-certificate", "secret-key"}

	tt := []struct {
		name               string
		existingSecrets    []*corev1.Secret
		cqlOptions         *scyllav1alpha1.ScyllaDBManagerCQLOptions
		expected           cqlConnection
		expectedErrMessage string
	}{
		{
			name:            "nil options return no connection options",
			existingSecrets: []*corev1.Secret{credentialsSecret, clientTLSKeyPairSecret},
			cqlOptions:      nil,
			expected:        cqlConnection{},
		},
		{
			name:            "empty options return no connection options",
			existingSecrets: []*corev1.Secret{credentialsSecret, clientTLSKeyPairSecret},
			cqlOptions:      &scyllav1alpha1.ScyllaDBManagerCQLOptions{},
			expected:        cqlConnection{},
		},
		{
			name:            "credentials only",
			existingSecrets: []*corev1.Secret{credentialsSecret},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
			},
			expected: cqlConnection{
				username: "secret-username",
				password: "secret-password",
			},
		},
		{
			name:            "credentials and client TLS key pair",
			existingSecrets: []*corev1.Secret{credentialsSecret, clientTLSKeyPairSecret},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef:      &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
				ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
			},
			expected: cqlConnection{
				username:          "secret-username",
				password:          "secret-password",
				clientCertificate: []byte("secret-certificate"),
				clientKey:         []byte("secret-key"),
			},
		},
		{
			name:            "missing credentials Secret",
			existingSecrets: []*corev1.Secret{clientTLSKeyPairSecret},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
			},
			expectedErrMessage: `can't get CQL credentials: can't get Secret "scylla/manager-cql-credentials": secret "manager-cql-credentials" not found`,
		},
		{
			name:            "missing client TLS key pair Secret",
			existingSecrets: []*corev1.Secret{credentialsSecret},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef:      &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
				ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
			},
			expectedErrMessage: `can't get CQL client TLS key pair: can't get Secret "scylla/basic-local-user-admin": secret "basic-local-user-admin" not found`,
		},
		{
			name: "missing password key",
			existingSecrets: []*corev1.Secret{
				newSecret("manager-cql-credentials", map[string][]byte{
					"username": []byte("secret-username"),
				}),
			},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
			},
			expectedErrMessage: `can't get CQL credentials: key "password" is missing in Secret "scylla/manager-cql-credentials"`,
		},
		{
			name: "empty username key",
			existingSecrets: []*corev1.Secret{
				newSecret("manager-cql-credentials", map[string][]byte{
					"username": {},
					"password": []byte("secret-password"),
				}),
			},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
			},
			expectedErrMessage: `can't get CQL credentials: key "username" in Secret "scylla/manager-cql-credentials" is empty`,
		},
		{
			name: "missing client key",
			existingSecrets: []*corev1.Secret{
				credentialsSecret,
				newSecret("basic-local-user-admin", map[string][]byte{
					"tls.crt": []byte("secret-certificate"),
				}),
			},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				CredentialsSecretRef:      &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
				ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
			},
			expectedErrMessage: `can't get CQL client TLS key pair: key "tls.key" is missing in Secret "scylla/basic-local-user-admin"`,
		},
		{
			name: "empty client certificate",
			existingSecrets: []*corev1.Secret{
				newSecret("basic-local-user-admin", map[string][]byte{
					"tls.crt": {},
					"tls.key": []byte("secret-key"),
				}),
			},
			cqlOptions: &scyllav1alpha1.ScyllaDBManagerCQLOptions{
				ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
			},
			expectedErrMessage: `can't get CQL client TLS key pair: key "tls.crt" in Secret "scylla/basic-local-user-admin" is empty`,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			secretIndexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
			for _, secret := range tc.existingSecrets {
				err := secretIndexer.Add(secret)
				if err != nil {
					t.Fatal(err)
				}
			}

			smcrc := &Controller{
				secretLister: corev1listers.NewSecretLister(secretIndexer),
			}

			got, err := smcrc.getCQLConnection("scylla", tc.cqlOptions)

			var gotErrMessage string
			if err != nil {
				gotErrMessage = err.Error()
			}
			if gotErrMessage != tc.expectedErrMessage {
				t.Fatalf("expected and got error messages differ:\n%s\n", cmp.Diff(tc.expectedErrMessage, gotErrMessage))
			}

			for _, secretValue := range secretValues {
				if strings.Contains(gotErrMessage, secretValue) {
					t.Errorf("error message %q contains a secret value", gotErrMessage)
				}
			}

			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected and got CQL connections differ:\n%s\n", cmp.Diff(tc.expected, got, cmp.AllowUnexported(cqlConnection{})))
			}
		})
	}
}

func TestController_enqueueThroughCQLSecretReference(t *testing.T) {
	t.Parallel()

	newSMCR := func(namespace, name string, cqlOptions *scyllav1alpha1.ScyllaDBManagerCQLOptions) *scyllav1alpha1.ScyllaDBManagerClusterRegistration {
		return &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
			},
			Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
				CQL: cqlOptions,
			},
		}
	}

	existingSMCRs := []*scyllav1alpha1.ScyllaDBManagerClusterRegistration{
		newSMCR("scylla", "no-cql-options", nil),
		newSMCR("scylla", "credentials", &scyllav1alpha1.ScyllaDBManagerCQLOptions{
			CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
		}),
		newSMCR("scylla", "client-tls-key-pair", &scyllav1alpha1.ScyllaDBManagerCQLOptions{
			ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
		}),
		newSMCR("scylla", "both", &scyllav1alpha1.ScyllaDBManagerCQLOptions{
			CredentialsSecretRef:      &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
			ClientTLSKeyPairSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "basic-local-user-admin"},
		}),
		newSMCR("other", "credentials", &scyllav1alpha1.ScyllaDBManagerCQLOptions{
			CredentialsSecretRef: &scyllav1alpha1.LocalObjectReference{Name: "manager-cql-credentials"},
		}),
	}

	tt := []struct {
		name         string
		secret       *corev1.Secret
		expectedKeys []string
	}{
		{
			name: "credentials Secret enqueues the referencing registrations in its namespace",
			secret: &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "manager-cql-credentials", Namespace: "scylla"},
			},
			expectedKeys: []string{"scylla/both", "scylla/credentials"},
		},
		{
			name: "client TLS key pair Secret enqueues the referencing registrations in its namespace",
			secret: &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "basic-local-user-admin", Namespace: "scylla"},
			},
			expectedKeys: []string{"scylla/both", "scylla/client-tls-key-pair"},
		},
		{
			name: "Secret in another namespace enqueues only the registrations in that namespace",
			secret: &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "manager-cql-credentials", Namespace: "other"},
			},
			expectedKeys: []string{"other/credentials"},
		},
		{
			name: "unreferenced Secret enqueues nothing",
			secret: &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "unrelated", Namespace: "scylla"},
			},
			expectedKeys: []string{},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			smcrIndexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
			for _, smcr := range existingSMCRs {
				err := smcrIndexer.Add(smcr)
				if err != nil {
					t.Fatal(err)
				}
			}
			smcrLister := scyllav1alpha1listers.NewScyllaDBManagerClusterRegistrationLister(smcrIndexer)

			queue := workqueue.NewTypedRateLimitingQueue[string](workqueue.DefaultTypedControllerRateLimiter[string]())
			defer queue.ShutDown()

			handlers, err := controllerhelpers.NewHandlers[*scyllav1alpha1.ScyllaDBManagerClusterRegistration](
				queue,
				keyFunc,
				scheme.Scheme,
				scyllaDBManagerClusterRegistrationControllerGVK,
				kubeinterfaces.NamespacedGetList[*scyllav1alpha1.ScyllaDBManagerClusterRegistration]{
					GetFunc: func(namespace, name string) (*scyllav1alpha1.ScyllaDBManagerClusterRegistration, error) {
						return smcrLister.ScyllaDBManagerClusterRegistrations(namespace).Get(name)
					},
					ListFunc: func(namespace string, selector labels.Selector) ([]*scyllav1alpha1.ScyllaDBManagerClusterRegistration, error) {
						return smcrLister.ScyllaDBManagerClusterRegistrations(namespace).List(selector)
					},
				},
			)
			if err != nil {
				t.Fatal(err)
			}

			smcrc := &Controller{
				scyllaDBManagerClusterRegistrationLister: smcrLister,
				queue:                                    queue,
				handlers:                                 handlers,
			}

			smcrc.enqueueThroughCQLSecretReference(0, tc.secret, controllerhelpers.HandlerOperationTypeUpdate)

			gotKeys := make([]string, 0, queue.Len())
			for queue.Len() > 0 {
				key, _ := queue.Get()
				gotKeys = append(gotKeys, key)
				queue.Done(key)
			}
			slices.Sort(gotKeys)

			if !slices.Equal(gotKeys, tc.expectedKeys) {
				t.Errorf("expected and got enqueued keys differ:\n%s\n", cmp.Diff(tc.expectedKeys, gotKeys))
			}
		})
	}
}

type fakeScyllaDBManagerClusterClient struct {
	clusters  []*managerclient.Cluster
	updateErr error
	createErr error

	createCalls int
	updateCalls int
}

func (f *fakeScyllaDBManagerClusterClient) GetCluster(_ context.Context, clusterID string) (*managerclient.Cluster, error) {
	for _, cluster := range f.clusters {
		if cluster.ID == clusterID {
			return cluster, nil
		}
	}
	return nil, errors.New("not found")
}

func (f *fakeScyllaDBManagerClusterClient) ListClusters(context.Context) (managerclient.ClusterSlice, error) {
	return f.clusters, nil
}

func (f *fakeScyllaDBManagerClusterClient) CreateCluster(context.Context, *managerclient.Cluster) (string, error) {
	f.createCalls++
	if f.createErr != nil {
		return "", f.createErr
	}
	return "created-id", nil
}

func (f *fakeScyllaDBManagerClusterClient) UpdateCluster(context.Context, *managerclient.Cluster) error {
	f.updateCalls++
	return f.updateErr
}

func (f *fakeScyllaDBManagerClusterClient) DeleteCluster(context.Context, string) error {
	return nil
}

func TestController_syncManagerCluster(t *testing.T) {
	t.Parallel()

	const (
		smcrUID  = "smcr-uid"
		otherUID = "other-uid"
	)

	smcr := &scyllav1alpha1.ScyllaDBManagerClusterRegistration{
		ObjectMeta: metav1.ObjectMeta{Name: "smcr", Namespace: "scylla", UID: smcrUID},
		Spec: scyllav1alpha1.ScyllaDBManagerClusterRegistrationSpec{
			ScyllaDBClusterRef: scyllav1alpha1.LocalScyllaDBReference{
				Kind: scyllav1alpha1.ScyllaDBDatacenterGVK.Kind,
				Name: "basic",
			},
		},
	}

	required, err := makeRequiredScyllaDBManagerCluster(scyllaDBManagerClusterName(smcr), smcrUID, "host", "token", cqlConnection{username: "user", password: "pass"})
	if err != nil {
		t.Fatal(err)
	}
	requiredHash := required.Labels[naming.ManagedHash]

	existingCluster := func(ownerUID, managedHash string) *managerclient.Cluster {
		return &managerclient.Cluster{
			ID:   "existing-id",
			Name: required.Name,
			Labels: map[string]string{
				naming.OwnerUIDLabel: ownerUID,
				naming.ManagedHash:   managedHash,
			},
		}
	}

	tt := []struct {
		name                string
		clusters            []*managerclient.Cluster
		statusManagedHash   *string
		updateErr           error
		createErr           error
		expectedErr         bool
		expectedCreateCalls int
		expectedUpdateCalls int
		expectedManagedHash *string
	}{
		{
			name:                "creating the cluster records the managed hash",
			expectedCreateCalls: 1,
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "failed create leaves the managed hash unchanged",
			createErr:           errors.New("create failed"),
			expectedErr:         true,
			expectedCreateCalls: 1,
		},
		{
			name:                "matching label and empty status updates the cluster and records the managed hash",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, requiredHash)},
			expectedUpdateCalls: 1,
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "matching label and different status updates the cluster and records the managed hash",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, requiredHash)},
			statusManagedHash:   pointer.Ptr("old-hash"),
			expectedUpdateCalls: 1,
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "matching label and matching status does not update the cluster",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, requiredHash)},
			statusManagedHash:   pointer.Ptr(requiredHash),
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "different label updates the cluster and records the managed hash",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, "old-hash")},
			statusManagedHash:   pointer.Ptr(requiredHash),
			expectedUpdateCalls: 1,
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "different owner updates the cluster and records the managed hash",
			clusters:            []*managerclient.Cluster{existingCluster(otherUID, requiredHash)},
			statusManagedHash:   pointer.Ptr(requiredHash),
			expectedUpdateCalls: 1,
			expectedManagedHash: pointer.Ptr(requiredHash),
		},
		{
			name:                "failed update with an empty status keeps it empty",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, requiredHash)},
			updateErr:           errors.New("update failed"),
			expectedErr:         true,
			expectedUpdateCalls: 1,
		},
		{
			name:                "failed update keeps the previous managed hash",
			clusters:            []*managerclient.Cluster{existingCluster(smcrUID, "old-hash")},
			statusManagedHash:   pointer.Ptr("old-hash"),
			updateErr:           errors.New("update failed"),
			expectedErr:         true,
			expectedUpdateCalls: 1,
			expectedManagedHash: pointer.Ptr("old-hash"),
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := &fakeScyllaDBManagerClusterClient{
				clusters:  tc.clusters,
				updateErr: tc.updateErr,
				createErr: tc.createErr,
			}
			status := &scyllav1alpha1.ScyllaDBManagerClusterRegistrationStatus{
				ManagedHash: tc.statusManagedHash,
			}

			_, err := (&Controller{}).syncManagerCluster(t.Context(), smcr, status, client, pointer.Ptr(*required))
			if (err != nil) != tc.expectedErr {
				t.Fatalf("expected error %t, got %v", tc.expectedErr, err)
			}

			if client.createCalls != tc.expectedCreateCalls {
				t.Errorf("expected %d create calls, got %d", tc.expectedCreateCalls, client.createCalls)
			}
			if client.updateCalls != tc.expectedUpdateCalls {
				t.Errorf("expected %d update calls, got %d", tc.expectedUpdateCalls, client.updateCalls)
			}
			if !reflect.DeepEqual(status.ManagedHash, tc.expectedManagedHash) {
				t.Errorf("expected and got managed hashes differ:\n%s\n", cmp.Diff(tc.expectedManagedHash, status.ManagedHash))
			}
		})
	}
}
