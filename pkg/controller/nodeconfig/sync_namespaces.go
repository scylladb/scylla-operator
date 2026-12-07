// Copyright (C) 2021 ScyllaDB

package nodeconfig

import (
	"context"
	"fmt"

	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/resourceapply"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// syncNamespaces creates the node tuning namespace when it's missing.
// An existing namespace is never modified or deleted: it may have been created by the user and hold objects the
// operator doesn't own.
func (ncc *Controller) syncNamespaces(ctx context.Context, nc *scyllav1alpha1.NodeConfig) ([]metav1.Condition, error) {
	var progressingConditions []metav1.Condition

	ns, err := ncc.namespaceLister.Get(ncc.namespace)
	if err == nil {
		if ns.DeletionTimestamp != nil {
			progressingConditions = append(progressingConditions, metav1.Condition{
				Type:               namespaceControllerProgressingCondition,
				Status:             metav1.ConditionTrue,
				ObservedGeneration: nc.Generation,
				Reason:             "AwaitingNamespaceDeletion",
				Message:            fmt.Sprintf("Awaiting the deletion of Namespace %q to finish before recreating it.", ncc.namespace),
			})
		}

		return progressingConditions, nil
	}
	if !apierrors.IsNotFound(err) {
		return progressingConditions, fmt.Errorf("can't get Namespace %q: %w", ncc.namespace, err)
	}

	required := makeNodeTuningNamespace(ncc.namespace)
	_, err = ncc.kubeClient.CoreV1().Namespaces().Create(ctx, required, metav1.CreateOptions{})
	resourceapply.ReportCreateEvent(ncc.eventRecorder, required, err)
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return progressingConditions, fmt.Errorf("can't create Namespace %q: %w", required.Name, err)
	}

	controllerhelpers.AddGenericProgressingStatusCondition(&progressingConditions, namespaceControllerProgressingCondition, required, "create", nc.Generation)

	return progressingConditions, nil
}
