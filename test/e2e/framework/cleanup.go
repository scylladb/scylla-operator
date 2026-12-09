package framework

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	"github.com/scylladb/scylla-operator/pkg/gather/collect"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/pointer"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	apimachineryutilwait "k8s.io/apimachinery/pkg/util/wait"
	cacheddiscovery "k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	"k8s.io/klog/v2"
)

type Cleaner interface {
	Cleanup(ctx context.Context)
}

type Collector interface {
	CollectToLog(ctx context.Context)
	Collect(ctx context.Context, artifactsDir string, ginkgoNamespace string)
}

const namespaceDeletionRequeueAnnotation = "e2e.scylla-operator.scylladb.com/namespace-deletion-requeue"

type namespaceCleaner struct {
	Client        kubernetes.Interface
	DynamicClient dynamic.Interface
	NS            *corev1.Namespace
}

func (nc *namespaceCleaner) Cleanup(ctx context.Context) {
	By("Destroying namespace %q.", nc.NS.Name)
	err := nc.Client.CoreV1().Namespaces().Delete(
		ctx,
		nc.NS.Name,
		metav1.DeleteOptions{
			GracePeriodSeconds: pointer.Ptr[int64](0),
			PropagationPolicy:  pointer.Ptr(metav1.DeletePropagationForeground),
			Preconditions: &metav1.Preconditions{
				UID: &nc.NS.UID,
			},
		},
	)
	o.Expect(err).NotTo(o.HaveOccurred())

	// The namespace controller deletes the pods with their own terminationGracePeriodSeconds, which ScyllaDB Pods spend
	// draining and sleeping in their preStop hook. The test is over, so we don't need them to shut down gracefully.
	// The namespace controller only processes the namespace 5s after its deletion, so this delete comes first.
	// Like the requeue below, it only speeds up the removal, so we don't fail the cleanup if it doesn't go through.
	By("Deleting pods in namespace %q with a 1s grace period.", nc.NS.Name)
	err = nc.Client.CoreV1().Pods(nc.NS.Name).DeleteCollection(
		ctx,
		metav1.DeleteOptions{
			GracePeriodSeconds: pointer.Ptr[int64](1),
		},
		metav1.ListOptions{},
	)
	if err != nil {
		klog.ErrorS(err, "Can't delete pods, they will terminate with their own grace period.", "Namespace", nc.NS.Name)
	}

	// The namespace controller requeues a namespace based on the terminationGracePeriodSeconds of the non-terminal pods
	// that remain in it (900s for ScyllaDB Pods) and doesn't watch pods, so after they're gone the namespace isn't
	// revisited until the controller's next resync (5 minutes by default).
	// To avoid that, we wait for the pods to terminate and update the namespace, which makes the controller requeue it.
	By("Waiting for pods in namespace %q to terminate.", nc.NS.Name)
	err = apimachineryutilwait.PollUntilContextCancel(ctx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
		podList, err := nc.Client.CoreV1().Pods(nc.NS.Name).List(ctx, metav1.ListOptions{})
		if err != nil {
			klog.ErrorS(err, "Can't list pods, retrying.", "Namespace", nc.NS.Name)
			return false, nil
		}

		// Match the namespace controller, which disregards terminal pods in its estimate.
		var nonTerminalPods []string
		for _, pod := range podList.Items {
			if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
				nonTerminalPods = append(nonTerminalPods, pod.Name)
			}
		}
		if len(nonTerminalPods) != 0 {
			klog.V(2).InfoS("Waiting for pods to terminate.", "Namespace", nc.NS.Name, "Pods", nonTerminalPods)
			return false, nil
		}

		return true, nil
	})
	o.Expect(err).NotTo(o.HaveOccurred())

	// The requeue only speeds up the removal, so we don't fail the cleanup if it doesn't go through.
	By("Requeuing namespace %q in the namespace controller.", nc.NS.Name)
	patch, err := json.Marshal(map[string]any{
		"metadata": map[string]any{
			"annotations": map[string]string{
				namespaceDeletionRequeueAnnotation: time.Now().UTC().Format(time.RFC3339Nano),
			},
		},
	})
	o.Expect(err).NotTo(o.HaveOccurred())
	_, err = nc.Client.CoreV1().Namespaces().Patch(ctx, nc.NS.Name, types.MergePatchType, patch, metav1.PatchOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		klog.ErrorS(err, "Can't requeue namespace, its removal may take until the namespace controller's next resync.", "Namespace", nc.NS.Name)
	}

	// We have deleted only the namespace object, but it can still be there with deletionTimestamp set.
	By("Waiting for namespace %q to be removed.", nc.NS.Name)
	err = WaitForObjectDeletion(ctx, nc.DynamicClient, corev1.SchemeGroupVersion.WithResource("namespaces"), "", nc.NS.Name, &nc.NS.UID)
	o.Expect(err).NotTo(o.HaveOccurred())
	klog.InfoS("Namespace removed.", "Namespace", nc.NS.Name)
}

type namespaceCollector struct {
	RestConfig    *rest.Config
	Client        kubernetes.Interface
	DynamicClient dynamic.Interface
	NamespaceName string
}

func (nc *namespaceCollector) CollectToLog(ctx context.Context) {
	// Log events if the test failed.
	if g.CurrentSpecReport().Failed() {
		By("Collecting events from namespace %q.", nc.NamespaceName)
		DumpEventsInNamespace(ctx, nc.Client, nc.NamespaceName)
	}
}

func (nc *namespaceCollector) Collect(ctx context.Context, artifactsDir string, _ string) {
	By("Collecting dumps from namespace %q.", nc.NamespaceName)

	err := DumpNamespace(ctx, nc.RestConfig, cacheddiscovery.NewMemCacheClient(nc.Client.Discovery()), nc.DynamicClient, nc.Client.CoreV1(), artifactsDir, nc.NamespaceName)
	o.Expect(err).NotTo(o.HaveOccurred())
}

type NamespaceCleanerCollector struct {
	*namespaceCleaner
	*namespaceCollector
}

var _ Cleaner = &NamespaceCleanerCollector{}
var _ Collector = &NamespaceCleanerCollector{}

func NewNamespaceCleanerCollector(restConfig *rest.Config, client kubernetes.Interface, dynamicClient dynamic.Interface, namespace *corev1.Namespace) *NamespaceCleanerCollector {
	return &NamespaceCleanerCollector{
		namespaceCleaner: &namespaceCleaner{
			Client:        client,
			DynamicClient: dynamicClient,
			NS:            namespace,
		},
		namespaceCollector: &namespaceCollector{
			RestConfig:    restConfig,
			Client:        client,
			DynamicClient: dynamicClient,
			NamespaceName: namespace.Name,
		},
	}
}

type RestoreStrategy string

const (
	RestoreStrategyRecreate RestoreStrategy = "Recreate"
	RestoreStrategyUpdate   RestoreStrategy = "Update"
	// RestoreStrategyUpdateIfExists is like RestoreStrategyUpdate, except that it doesn't recreate the object if it no
	// longer exists. Use it for objects whose deletion is an expected outcome of the test.
	RestoreStrategyUpdateIfExists RestoreStrategy = "UpdateIfExists"
)

type RestoringCleaner struct {
	restConfig      *rest.Config
	client          kubernetes.Interface
	dynamicClient   dynamic.Interface
	resourceInfo    collect.ResourceInfo
	object          *unstructured.Unstructured
	strategy        RestoreStrategy
	postCleanupHook func(ctx context.Context)
}

var _ Cleaner = &RestoringCleaner{}
var _ Collector = &RestoringCleaner{}

type RestoringCleanerOption func(*RestoringCleaner)

// WithPostCleanupHook makes the cleaner call the hook after it restores or deletes the object, e.g. to wait until the
// restored object takes effect.
func WithPostCleanupHook(hook func(ctx context.Context)) RestoringCleanerOption {
	return func(rc *RestoringCleaner) {
		rc.postCleanupHook = hook
	}
}

func NewRestoringCleaner(ctx context.Context, restConfig *rest.Config, client kubernetes.Interface, dynamicClient dynamic.Interface, resourceInfo collect.ResourceInfo, namespace string, name string, strategy RestoreStrategy, options ...RestoringCleanerOption) *RestoringCleaner {
	g.By(fmt.Sprintf("Snapshotting object %s %q", resourceInfo.Resource, naming.ManualRef(namespace, name)))

	if resourceInfo.Scope.Name() == meta.RESTScopeNameNamespace {
		o.Expect(namespace).NotTo(o.BeEmpty())
	}

	obj, err := dynamicClient.Resource(resourceInfo.Resource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		klog.InfoS("No existing object found", "GVR", resourceInfo.Resource, "Instance", naming.ManualRef(namespace, name))
		obj = &unstructured.Unstructured{
			Object: map[string]interface{}{},
		}
		obj.SetNamespace(namespace)
		obj.SetName(name)
		obj.SetUID("")
	} else {
		o.Expect(err).NotTo(o.HaveOccurred())
		klog.InfoS("Snapshotted object", "GVR", resourceInfo.Resource, "Instance", naming.ManualRef(namespace, name), "UID", obj.GetUID())
	}

	rc := &RestoringCleaner{
		restConfig:    restConfig,
		client:        client,
		dynamicClient: dynamicClient,
		resourceInfo:  resourceInfo,
		object:        obj,
		strategy:      strategy,
	}
	for _, option := range options {
		option(rc)
	}

	return rc
}

func (rc *RestoringCleaner) getCleansedObject() *unstructured.Unstructured {
	obj := rc.object.DeepCopy()
	obj.SetResourceVersion("")
	obj.SetUID("")
	obj.SetCreationTimestamp(metav1.Time{})
	obj.SetDeletionTimestamp(nil)
	return obj
}

func (rc *RestoringCleaner) CollectToLog(ctx context.Context) {}

func (rc *RestoringCleaner) Collect(ctx context.Context, clusterArtifactsDir string, ginkgoNamespace string) {
	artifactsDir := clusterArtifactsDir
	if len(artifactsDir) != 0 && rc.resourceInfo.Scope.Name() == meta.RESTScopeNameRoot {
		// We have to prevent global object dumps being overwritten with each "It" block.
		artifactsDir = filepath.Join(artifactsDir, "cluster-scoped-per-ns", ginkgoNamespace)
	}

	By("Collecting global %s %q for namespace %q.", rc.resourceInfo.Resource, naming.ObjRef(rc.object), ginkgoNamespace)

	err := DumpResource(
		ctx,
		rc.restConfig,
		rc.client.Discovery(),
		rc.dynamicClient,
		rc.client.CoreV1(),
		artifactsDir,
		&rc.resourceInfo,
		rc.object.GetNamespace(),
		rc.object.GetName(),
	)
	if apierrors.IsNotFound(err) {
		klog.V(2).InfoS("Skipping object collection because it no longer exists", "Ref", naming.ObjRef(rc.object), "Resource", rc.resourceInfo.Resource)
	} else {
		o.Expect(err).NotTo(o.HaveOccurred())
	}
}

func (rc *RestoringCleaner) DeleteObject(ctx context.Context, ignoreNotFound bool) {
	By("Deleting object %s %q.", rc.resourceInfo.Resource, naming.ObjRef(rc.object))
	err := rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(rc.object.GetNamespace()).Delete(
		ctx,
		rc.object.GetName(),
		metav1.DeleteOptions{
			GracePeriodSeconds: pointer.Ptr[int64](0),
			PropagationPolicy:  pointer.Ptr(metav1.DeletePropagationForeground),
		},
	)
	if apierrors.IsNotFound(err) && ignoreNotFound {
		return
	}
	o.Expect(err).NotTo(o.HaveOccurred())

	// We have deleted only the object, but it can still be there with deletionTimestamp set.
	By("Waiting for object %s %q to be removed.", rc.resourceInfo.Resource, naming.ObjRef(rc.object))
	err = WaitForObjectDeletion(ctx, rc.dynamicClient, rc.resourceInfo.Resource, rc.object.GetNamespace(), rc.object.GetName(), nil)
	o.Expect(err).NotTo(o.HaveOccurred())
	By("Object %s %q has been removed.", rc.resourceInfo.Resource, naming.ObjRef(rc.object))
}

func (rc *RestoringCleaner) recreateObject(ctx context.Context) {
	o.Expect(rc.object.GetUID()).NotTo(o.BeEmpty())

	rc.DeleteObject(ctx, true)

	_, err := rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(rc.object.GetNamespace()).Create(ctx, rc.getCleansedObject(), metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (rc *RestoringCleaner) replaceObject(ctx context.Context) {
	o.Expect(rc.object.GetUID()).NotTo(o.BeEmpty())
	var err error
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var freshObj *unstructured.Unstructured
		freshObj, err = rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(rc.object.GetNamespace()).Get(ctx, rc.object.GetName(), metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			_, err = rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(rc.object.GetNamespace()).Create(ctx, rc.getCleansedObject(), metav1.CreateOptions{})
			return err
		}

		obj := rc.getCleansedObject()
		obj.SetResourceVersion(freshObj.GetResourceVersion())

		o.Expect(err).NotTo(o.HaveOccurred())
		_, err = rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(obj.GetNamespace()).Update(ctx, obj, metav1.UpdateOptions{})
		return err
	})
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (rc *RestoringCleaner) replaceObjectIfExists(ctx context.Context) {
	o.Expect(rc.object.GetUID()).NotTo(o.BeEmpty())

	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		freshObj, err := rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(rc.object.GetNamespace()).Get(ctx, rc.object.GetName(), metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			klog.V(2).InfoS("Skipping object restoration because it no longer exists", "GVR", rc.resourceInfo.Resource, "Instance", naming.ObjRef(rc.object))
			return nil
		}
		if err != nil {
			return err
		}

		obj := rc.getCleansedObject()
		obj.SetResourceVersion(freshObj.GetResourceVersion())

		_, err = rc.dynamicClient.Resource(rc.resourceInfo.Resource).Namespace(obj.GetNamespace()).Update(ctx, obj, metav1.UpdateOptions{})
		return err
	})
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (rc *RestoringCleaner) restoreObject(ctx context.Context) {
	By("Restoring original object %s %q.", rc.resourceInfo.Resource, naming.ObjRef(rc.object))
	switch rc.strategy {
	case RestoreStrategyRecreate:
		rc.recreateObject(ctx)
	case RestoreStrategyUpdate:
		rc.replaceObject(ctx)
	case RestoreStrategyUpdateIfExists:
		rc.replaceObjectIfExists(ctx)
	default:
		g.Fail(fmt.Sprintf("unexpected strategy %q", rc.strategy))
	}
}

func (rc *RestoringCleaner) Cleanup(ctx context.Context) {
	if len(rc.object.GetUID()) == 0 {
		rc.DeleteObject(ctx, true)
	} else {
		rc.restoreObject(ctx)
	}

	if rc.postCleanupHook != nil {
		rc.postCleanupHook(ctx)
	}
}
