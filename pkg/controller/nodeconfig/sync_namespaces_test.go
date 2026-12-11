// Copyright (c) 2026 ScyllaDB.

package nodeconfig

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func Test_checkNamespace(t *testing.T) {
	t.Parallel()

	tt := []struct {
		name               string
		ns                 *corev1.Namespace
		expectedConditions []metav1.Condition
		expectedUsable     bool
	}{
		{
			name: "missing Namespace",
			ns:   nil,
			expectedConditions: []metav1.Condition{
				{
					Type:               "NamespaceControllerProgressing",
					Status:             metav1.ConditionTrue,
					Reason:             "WaitingForNamespace",
					Message:            fmt.Sprintf("Waiting for Namespace %q to be created.", testNodeTuningNamespace),
					ObservedGeneration: 2,
				},
			},
			expectedUsable: false,
		},
		{
			name: "terminating Namespace",
			ns: &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name:              testNodeTuningNamespace,
					DeletionTimestamp: new(metav1.Now()),
				},
			},
			expectedConditions: []metav1.Condition{
				{
					Type:               "NamespaceControllerProgressing",
					Status:             metav1.ConditionTrue,
					Reason:             "WaitingForNamespace",
					Message:            fmt.Sprintf("Waiting for Namespace %q to finish terminating and to be recreated.", testNodeTuningNamespace),
					ObservedGeneration: 2,
				},
			},
			expectedUsable: false,
		},
		{
			name: "existing Namespace",
			ns: &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: testNodeTuningNamespace,
				},
			},
			expectedConditions: nil,
			expectedUsable:     true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gotConditions := checkNamespace(testNodeTuningNamespace, tc.ns, 2)
			if diff := cmp.Diff(tc.expectedConditions, gotConditions); diff != "" {
				t.Errorf("expected and actual conditions differ: %s", diff)
			}

			gotUsable := isNamespaceUsable(tc.ns)
			if gotUsable != tc.expectedUsable {
				t.Errorf("expected usable %t, got %t", tc.expectedUsable, gotUsable)
			}
		})
	}
}
