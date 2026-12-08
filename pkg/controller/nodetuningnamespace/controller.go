// Copyright (c) 2026 ScyllaDB.

package nodetuningnamespace

import (
	"context"
	"fmt"

	"github.com/scylladb/scylla-operator/pkg/ctrlclient"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/resourceapply"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/workqueue"
	"k8s.io/klog/v2"
	ctrlbuilder "sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	ctrlmanager "sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

const (
	// ControllerName names the controller within controller-runtime: in its logs, metrics and the workqueue.
	ControllerName = "nodetuningnamespace"

	podSecurityEnforceLabel = "pod-security.kubernetes.io/enforce"
	podSecurityPrivileged   = "privileged"
)

// Controller creates the node tuning Namespace whenever it doesn't exist, so that users can put objects in it, such
// as image pull Secrets, before they create a NodeConfig. It never changes or deletes an existing Namespace: the
// Pod Security labels an admin set and everything the Namespace holds stay as they are.
type Controller struct {
	client        ctrlclient.ReadYourWritesClient
	eventRecorder record.EventRecorder
}

var _ reconcile.Reconciler = &Controller{}

func NewController(c ctrlclient.ReadYourWritesClient, eventRecorder record.EventRecorder) *Controller {
	return &Controller{
		client:        c,
		eventRecorder: eventRecorder,
	}
}

// SetupWithManager registers the controller with the manager. The Namespace watch requeues the Namespace when it's
// deleted; the start source enqueues it once at start, when there's no event for a Namespace that doesn't exist.
func (c *Controller) SetupWithManager(mgr ctrlmanager.Manager, options controller.Options) error {
	return ctrlbuilder.ControllerManagedBy(mgr).
		Named(ControllerName).
		For(&corev1.Namespace{}, ctrlbuilder.WithPredicates(predicate.NewPredicateFuncs(func(obj client.Object) bool {
			return obj.GetName() == naming.ScyllaOperatorNodeTuningNamespace
		}))).
		WatchesRawSource(source.Func(func(ctx context.Context, q workqueue.TypedRateLimitingInterface[reconcile.Request]) error {
			q.Add(reconcile.Request{
				NamespacedName: client.ObjectKey{Name: naming.ScyllaOperatorNodeTuningNamespace},
			})
			return nil
		})).
		WithOptions(options).
		Complete(c)
}

func (c *Controller) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	ns, err := ctrlclient.Get[corev1.Namespace](ctx, c.client.Client(), "", req.Name)
	if err == nil {
		// A Namespace that is being deleted is left to finish: its removal enqueues it again.
		klog.V(4).InfoS("Namespace exists", "Namespace", klog.KObj(ns), "Terminating", ns.DeletionTimestamp != nil)
		return reconcile.Result{}, nil
	}
	if !apierrors.IsNotFound(err) {
		return reconcile.Result{}, fmt.Errorf("can't get Namespace %q: %w", req.Name, err)
	}

	ns = makeNamespace(req.Name)
	err = c.client.Client().Create(ctx, ns)
	if apierrors.IsAlreadyExists(err) {
		// Created by someone else since the read above; the watch delivers it.
		return reconcile.Result{}, nil
	}
	resourceapply.ReportCreateEvent(c.eventRecorder, ns, err)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("can't create Namespace %q: %w", req.Name, err)
	}

	klog.V(2).InfoS("Created Namespace", "Namespace", klog.KObj(ns))

	return reconcile.Result{}, nil
}

// makeNamespace returns the Namespace to create. Tuning Pods are privileged, so the Namespace enforces the privileged
// Pod Security level. It carries no node-config-name label: older operators delete the labelled Namespaces they don't
// expect.
func makeNamespace(name string) *corev1.Namespace {
	return &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				podSecurityEnforceLabel: podSecurityPrivileged,
			},
		},
	}
}
