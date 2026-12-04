// Copyright (C) 2021 ScyllaDB

package nodeconfig

import (
	"context"
	"fmt"

	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/kubeinterfaces"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/resourceapply"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	apimachineryutilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
)

// syncNamespaces creates the node tuning namespace when it's missing, and removes the node tuning objects left in
// other namespaces by an operator that ran with a different node tuning namespace.
// An existing namespace is never modified or deleted: it may have been created by the user and hold objects the
// operator doesn't own.
func (ncc *Controller) syncNamespaces(ctx context.Context, nc *scyllav1alpha1.NodeConfig) ([]metav1.Condition, error) {
	var progressingConditions []metav1.Condition

	// Delete has to be the first action to avoid getting stuck on quota.
	err := ncc.pruneObjectsOutsideNodeTuningNamespace(ctx, nc)
	if err != nil {
		return progressingConditions, fmt.Errorf("can't prune node tuning objects outside of namespace %q: %w", ncc.namespace, err)
	}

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

func (ncc *Controller) pruneObjectsOutsideNodeTuningNamespace(ctx context.Context, nc *scyllav1alpha1.NodeConfig) error {
	sharedSelector := labels.SelectorFromSet(labels.Set{
		naming.NodeConfigNameLabel: naming.NodeConfigAppName,
	})
	ncSelector := labels.SelectorFromSet(labels.Set{
		naming.NodeConfigNameLabel: nc.Name,
	})

	var errs []error

	daemonSets, err := ncc.daemonSetLister.List(ncSelector)
	if err != nil {
		errs = append(errs, fmt.Errorf("can't list DaemonSets: %w", err))
	} else {
		errs = append(errs, pruneOutsideNamespace(ctx, ncc.namespace, controlledBy(nc, daemonSets), func(namespace string) deleteFunc {
			return ncc.kubeClient.AppsV1().DaemonSets(namespace).Delete
		}, ncc.eventRecorder))
	}

	configMaps, err := ncc.configMapLister.List(ncSelector)
	if err != nil {
		errs = append(errs, fmt.Errorf("can't list ConfigMaps: %w", err))
	} else {
		errs = append(errs, pruneOutsideNamespace(ctx, ncc.namespace, controlledBy(nc, configMaps), func(namespace string) deleteFunc {
			return ncc.kubeClient.CoreV1().ConfigMaps(namespace).Delete
		}, ncc.eventRecorder))
	}

	roleBindings, err := ncc.roleBindingLister.List(sharedSelector)
	if err != nil {
		errs = append(errs, fmt.Errorf("can't list RoleBindings: %w", err))
	} else {
		errs = append(errs, pruneOutsideNamespace(ctx, ncc.namespace, roleBindings, func(namespace string) deleteFunc {
			return ncc.kubeClient.RbacV1().RoleBindings(namespace).Delete
		}, ncc.eventRecorder))
	}

	roles, err := ncc.roleLister.List(sharedSelector)
	if err != nil {
		errs = append(errs, fmt.Errorf("can't list Roles: %w", err))
	} else {
		errs = append(errs, pruneOutsideNamespace(ctx, ncc.namespace, roles, func(namespace string) deleteFunc {
			return ncc.kubeClient.RbacV1().Roles(namespace).Delete
		}, ncc.eventRecorder))
	}

	serviceAccounts, err := ncc.serviceAccountLister.List(sharedSelector)
	if err != nil {
		errs = append(errs, fmt.Errorf("can't list ServiceAccounts: %w", err))
	} else {
		errs = append(errs, pruneOutsideNamespace(ctx, ncc.namespace, serviceAccounts, func(namespace string) deleteFunc {
			return ncc.kubeClient.CoreV1().ServiceAccounts(namespace).Delete
		}, ncc.eventRecorder))
	}

	return apimachineryutilerrors.NewAggregate(errs)
}

type deleteFunc func(ctx context.Context, name string, opts metav1.DeleteOptions) error

func controlledBy[T kubeinterfaces.ObjectInterface](nc *scyllav1alpha1.NodeConfig, objs []T) []T {
	var res []T
	for _, obj := range objs {
		if metav1.IsControlledBy(obj, nc) {
			res = append(res, obj)
		}
	}
	return res
}

func pruneOutsideNamespace[T kubeinterfaces.ObjectInterface](ctx context.Context, namespace string, objs []T, deleteFuncForNamespace func(namespace string) deleteFunc, eventRecorder record.EventRecorder) error {
	var errs []error
	for _, obj := range objs {
		if obj.GetNamespace() == namespace || obj.GetDeletionTimestamp() != nil {
			continue
		}

		uid := obj.GetUID()
		propagationPolicy := metav1.DeletePropagationBackground
		klog.V(2).InfoS("Pruning node tuning object outside of the node tuning namespace", "Ref", klog.KObj(obj), "NodeTuningNamespace", namespace)
		err := deleteFuncForNamespace(obj.GetNamespace())(ctx, obj.GetName(), metav1.DeleteOptions{
			Preconditions: &metav1.Preconditions{
				UID: &uid,
			},
			PropagationPolicy: &propagationPolicy,
		})
		resourceapply.ReportDeleteEvent(eventRecorder, obj, err)
		if err != nil && !apierrors.IsNotFound(err) {
			errs = append(errs, err)
		}
	}

	return apimachineryutilerrors.NewAggregate(errs)
}
