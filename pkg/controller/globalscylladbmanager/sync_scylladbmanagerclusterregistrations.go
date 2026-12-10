// Copyright (C) 2025 ScyllaDB

package globalscylladbmanager

import (
	"context"
	"fmt"
	"maps"
	"slices"

	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	"github.com/scylladb/scylla-operator/pkg/controllerhelpers"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/resourceapply"
	apimachineryutilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/klog/v2"
)

func (gsmc *Controller) syncScyllaDBManagerClusterRegistrations(
	ctx context.Context,
	scyllaDBDatacenters []*scyllav1alpha1.ScyllaDBDatacenter,
	scyllaDBManagerClusterRegistrations map[string]map[string]*scyllav1alpha1.ScyllaDBManagerClusterRegistration,
) error {
	var requiredScyllaDBManagerClusterRegistrations map[string][]*scyllav1alpha1.ScyllaDBManagerClusterRegistration
	var errs []error

	isGlobalScyllaDBManagerServicePresent, err := controllerhelpers.IsGlobalScyllaDBManagerServicePresent(gsmc.serviceLister, gsmc.globalScyllaDBManagerNamespace)
	if err != nil {
		return fmt.Errorf("can't check whether global ScyllaDB Manager Service is present: %w", err)
	}

	if !isGlobalScyllaDBManagerServicePresent {
		klog.V(4).InfoS("Global ScyllaDB Manager Service is not present, not creating any ScyllaDBManagerClusterRegistration objects for global ScyllaDB Manager instance.", "Service", naming.ManualRef(gsmc.globalScyllaDBManagerNamespace, naming.ScyllaManagerServiceName))
	} else {
		requiredScyllaDBManagerClusterRegistrations, err = makeScyllaDBManagerClusterRegistrations(scyllaDBDatacenters)
		if err != nil {
			return fmt.Errorf("can't make required ScyllaDBManagerClusterRegistration objects for global ScyllaDB Manager instance: %w", err)
		}
	}

	for ns, existing := range scyllaDBManagerClusterRegistrations {
		err = controllerhelpers.Prune(
			ctx,
			requiredScyllaDBManagerClusterRegistrations[ns],
			existing,
			&controllerhelpers.PruneControlFuncs{
				DeleteFunc: gsmc.scyllaClient.ScyllaV1alpha1().ScyllaDBManagerClusterRegistrations(ns).Delete,
			},
			gsmc.EventRecorder(),
		)
		if err != nil {
			errs = append(errs, fmt.Errorf("can't prune ScyllaDBManagerClusterRegistration(s) in Namespace %q: %w", ns, err))
		}
	}
	err = apimachineryutilerrors.NewAggregate(errs)
	if err != nil {
		return err
	}

	for _, smcr := range slices.Concat(slices.Collect(maps.Values(requiredScyllaDBManagerClusterRegistrations))...) {
		_, _, err = resourceapply.ApplyScyllaDBManagerClusterRegistration(ctx, gsmc.scyllaClient.ScyllaV1alpha1(), gsmc.scyllaDBManagerClusterRegistrationLister, gsmc.EventRecorder(), smcr, resourceapply.ApplyOptions{
			AllowMissingControllerRef: true,
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("can't apply ScyllaDBManagerClusterRegistration: %w", err))
		}
	}

	return apimachineryutilerrors.NewAggregate(errs)
}
