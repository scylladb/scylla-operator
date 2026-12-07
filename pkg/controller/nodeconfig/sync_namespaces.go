// Copyright (C) 2021 ScyllaDB

package nodeconfig

import (
	"fmt"

	"github.com/scylladb/scylla-operator/pkg/naming"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// isNamespaceUsable reports whether the node tuning Namespace can hold the NodeConfig's namespaced objects.
func isNamespaceUsable(ns *corev1.Namespace) bool {
	return ns != nil && ns.DeletionTimestamp == nil
}

// checkNamespace returns the progressing conditions for the node tuning Namespace ns, which is nil when the Namespace
// doesn't exist. The NodeConfig controller only waits for the Namespace: the operator creates it, and recreates it
// after it's deleted.
func checkNamespace(ns *corev1.Namespace, generation int64) []metav1.Condition {
	switch {
	case ns == nil:
		return []metav1.Condition{
			{
				Type:               namespaceControllerProgressingCondition,
				Status:             metav1.ConditionTrue,
				Reason:             "WaitingForNamespace",
				Message:            fmt.Sprintf("Waiting for Namespace %q to be created.", naming.ScyllaOperatorNodeTuningNamespace),
				ObservedGeneration: generation,
			},
		}

	case ns.DeletionTimestamp != nil:
		return []metav1.Condition{
			{
				Type:               namespaceControllerProgressingCondition,
				Status:             metav1.ConditionTrue,
				Reason:             "WaitingForNamespace",
				Message:            fmt.Sprintf("Waiting for Namespace %q to finish terminating and to be recreated.", ns.Name),
				ObservedGeneration: generation,
			},
		}

	default:
		return nil
	}
}
