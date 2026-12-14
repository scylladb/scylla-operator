//go:build envtest

package controllers

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	scyllainformers "github.com/scylladb/scylla-operator/pkg/client/scylla/informers/externalversions"
	"github.com/scylladb/scylla-operator/pkg/controller/nodetune"
	"github.com/scylladb/scylla-operator/pkg/cri"
	"github.com/scylladb/scylla-operator/pkg/kubelet"
	"github.com/scylladb/scylla-operator/pkg/naming"
	"github.com/scylladb/scylla-operator/pkg/pointer"
	"github.com/scylladb/scylla-operator/test/envtest"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	kubeinformers "k8s.io/client-go/informers"
	pb "k8s.io/cri-api/pkg/apis/runtime/v1"
	podresourcesv1 "k8s.io/kubelet/pkg/apis/podresources/v1"
)

// Arbitrary values for the API objects and the fakes. Nothing is read from the machine the test runs on. The
// container ID has to look like a real one, and the container's CPU has to be one of the node's CPUs.
const (
	envtestTunedNodeName         = "tuned-node"
	envtestScyllaDBUtilsImage    = "scylladb/scylla:envtest"
	envtestScyllaContainerID     = "5c7a1d0e9f3b"
	envtestScyllaProcessPID      = 4242
	envtestScyllaDataDirHostPath = "/var/lib/envtest/scylla"
	envtestTunedNodeCPUCount     = 4
	envtestScyllaContainerCPU    = 1
)

var _ = g.Describe("Node tuning controller with image pull secrets", func() {
	g.It("should create every tuning Job with its image pull secrets and replace the Jobs when they change", func(ctx g.SpecContext) {
		env := envtest.Setup(ctx)

		g.By("Starting the controller manager")
		runControllerManager(ctx, env)
		waitForScyllaOperatorConfigSingleton(ctx, env)

		g.By("Creating a Node and a NodeConfig for it")
		node, err := env.TypedKubeClient().CoreV1().Nodes().Create(ctx, &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name: envtestTunedNodeName,
				Labels: map[string]string{
					"envtest-node-config": "tuning-jobs",
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		nc, err := env.ScyllaClient().ScyllaV1alpha1().NodeConfigs().Create(ctx, &scyllav1alpha1.NodeConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name: "tuning-jobs",
			},
			Spec: scyllav1alpha1.NodeConfigSpec{
				Placement: scyllav1alpha1.NodeConfigPlacement{
					NodeSelector: map[string]string{
						"envtest-node-config": "tuning-jobs",
					},
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		g.By("Waiting for the node setup DaemonSet and the sysctls ConfigMap")
		var ds *appsv1.DaemonSet
		o.Eventually(func(eo o.Gomega, ctx context.Context) {
			ds, err = env.TypedKubeClient().AppsV1().DaemonSets(naming.DefaultScyllaOperatorNodeTuningNamespace).Get(ctx, fmt.Sprintf("%s-node-setup", nc.Name), metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())

			sysctlConfigMapName, err := naming.NodeConfigSysctlConfigMapName(nc)
			eo.Expect(err).NotTo(o.HaveOccurred())
			_, err = env.TypedKubeClient().CoreV1().ConfigMaps(naming.DefaultScyllaOperatorNodeTuningNamespace).Get(ctx, sysctlConfigMapName, metav1.GetOptions{})
			eo.Expect(err).NotTo(o.HaveOccurred())
		}).WithContext(ctx).WithTimeout(30 * time.Second).WithPolling(100 * time.Millisecond).Should(o.Succeed())

		// There's no DaemonSet controller in envtest, so the node setup Pod the controller runs in is created here.
		g.By("Creating the node setup Pod")
		selfPod, err := env.TypedKubeClient().CoreV1().Pods(naming.DefaultScyllaOperatorNodeTuningNamespace).Create(ctx, &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("%s-envtest", ds.Name),
				OwnerReferences: []metav1.OwnerReference{
					*metav1.NewControllerRef(ds, appsv1.SchemeGroupVersion.WithKind("DaemonSet")),
				},
			},
			Spec: corev1.PodSpec{
				NodeName: node.Name,
				Containers: []corev1.Container{
					{
						Name:  naming.NodeConfigAppName,
						Image: envtestOperatorImage,
					},
				},
			},
		}, metav1.CreateOptions{})
		o.Expect(err).NotTo(o.HaveOccurred())

		// The container Jobs are created only for running ScyllaDB Pods on the node, and the container perftune Job
		// only for Guaranteed ones.
		g.By("Creating a running Guaranteed ScyllaDB Pod on the node")
		scyllaPod := createRunningGuaranteedScyllaDBPod(ctx, env, node.Name)

		fakes := nodeTuneFakes{
			criClient: &fakeCRIClient{
				containerStatuses: map[string]*cri.ContainerStatus{
					envtestScyllaContainerID: {
						Status: &pb.ContainerStatus{
							Mounts: []*pb.Mount{
								{
									ContainerPath: naming.DataDir,
									HostPath:      envtestScyllaDataDirHostPath,
								},
							},
						},
						Info: cri.ContainerStatusInfo{
							PID: pointer.Ptr(envtestScyllaProcessPID),
						},
					},
				},
			},
			podResourcesClient: &fakePodResourcesClient{
				podResources: []*podresourcesv1.PodResources{
					{
						Name:      scyllaPod.Name,
						Namespace: scyllaPod.Namespace,
						Containers: []*podresourcesv1.ContainerResources{
							{
								Name:   naming.ScyllaContainerName,
								CpuIds: []int64{envtestScyllaContainerCPU},
							},
						},
					},
				},
			},
			host: &fakeHost{
				numCPU:              envtestTunedNodeCPUCount,
				ethernetInterfaces:  []net.Interface{{Name: "eth0"}},
				hasIrqBalanceConfig: false,
			},
		}

		// A change of the field rolls out the node setup DaemonSet, so the node setup daemon starts again with the new
		// image pull secrets.
		for _, imagePullSecrets := range [][]corev1.LocalObjectReference{
			{
				{Name: "registry-a"},
			},
			{
				{Name: "registry-b"},
				{Name: "registry-c"},
			},
			nil,
		} {
			g.By(fmt.Sprintf("Running the node tuning controller with image pull secrets %v", imagePullSecrets))
			stopNodeTuneController := runNodeTuneController(ctx, env, fakes, nc, node, selfPod.Name, imagePullSecrets)

			g.By("Expecting every tuning Job to use them")
			waitForTuningJobsImagePullSecrets(ctx, env, nc, node.Name, imagePullSecrets)

			stopNodeTuneController()
		}
	})
})

// createRunningGuaranteedScyllaDBPod creates a ScyllaDB Pod on the node with Guaranteed QoS and a running scylla
// container, in place of the StatefulSet controller and the kubelet.
func createRunningGuaranteedScyllaDBPod(ctx context.Context, e *envtest.Environment, nodeName string) *corev1.Pod {
	g.GinkgoHelper()

	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("1"),
		corev1.ResourceMemory: resource.MustParse("1Gi"),
	}
	pod, err := e.TypedKubeClient().CoreV1().Pods(e.Namespace()).Create(ctx, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "scylladb",
			Labels: naming.ScyllaLabels(),
		},
		Spec: corev1.PodSpec{
			NodeName: nodeName,
			Containers: []corev1.Container{
				{
					Name:  naming.ScyllaContainerName,
					Image: envtestScyllaDBUtilsImage,
					Resources: corev1.ResourceRequirements{
						Requests: resources,
						Limits:   resources,
					},
				},
			},
		},
	}, metav1.CreateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())
	o.Expect(pod.Status.QOSClass).To(o.Equal(corev1.PodQOSGuaranteed))

	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{
		{
			Name:        naming.ScyllaContainerName,
			Image:       envtestScyllaDBUtilsImage,
			ContainerID: fmt.Sprintf("containerd://%s", envtestScyllaContainerID),
			State: corev1.ContainerState{
				Running: &corev1.ContainerStateRunning{
					StartedAt: metav1.Now(),
				},
			},
		},
	}
	pod, err = e.TypedKubeClient().CoreV1().Pods(e.Namespace()).UpdateStatus(ctx, pod, metav1.UpdateOptions{})
	o.Expect(err).NotTo(o.HaveOccurred())

	return pod
}

type nodeTuneFakes struct {
	criClient          cri.Client
	podResourcesClient kubelet.PodResourcesClient
	host               nodetune.Host
}

// runNodeTuneController runs the node tuning controller as the node setup daemon does, with the fakes in place of the
// node's container runtime, kubelet and system. The returned function stops it and waits until it has stopped.
func runNodeTuneController(ctx context.Context, e *envtest.Environment, fakes nodeTuneFakes, nc *scyllav1alpha1.NodeConfig, node *corev1.Node, podName string, imagePullSecrets []corev1.LocalObjectReference) func() {
	g.GinkgoHelper()

	imagePullSecretNames := make([]string, 0, len(imagePullSecrets))
	for _, s := range imagePullSecrets {
		imagePullSecretNames = append(imagePullSecretNames, s.Name)
	}

	scyllaInformers := scyllainformers.NewSharedInformerFactory(e.ScyllaClient(), 0)
	namespacedKubeInformers := kubeinformers.NewSharedInformerFactoryWithOptions(e.TypedKubeClient(), 0, kubeinformers.WithNamespace(naming.DefaultScyllaOperatorNodeTuningNamespace))
	localNodeScyllaCoreInformers := kubeinformers.NewSharedInformerFactoryWithOptions(e.TypedKubeClient(), 0, kubeinformers.WithTweakListOptions(
		func(options *metav1.ListOptions) {
			options.LabelSelector = naming.ScyllaSelector().String()
			options.FieldSelector = fields.OneTermEqualSelector("spec.nodeName", node.Name).String()
		},
	))
	selfPodInformers := kubeinformers.NewSharedInformerFactoryWithOptions(e.TypedKubeClient(), 0, kubeinformers.WithNamespace(naming.DefaultScyllaOperatorNodeTuningNamespace), kubeinformers.WithTweakListOptions(
		func(options *metav1.ListOptions) {
			options.FieldSelector = fields.OneTermEqualSelector("metadata.name", podName).String()
		},
	))

	c, err := nodetune.NewController(
		e.TypedKubeClient(),
		e.ScyllaClient(),
		fakes.criClient,
		fakes.podResourcesClient,
		fakes.host,
		scyllaInformers.Scylla().V1alpha1().NodeConfigs(),
		localNodeScyllaCoreInformers.Core().V1().Pods(),
		namespacedKubeInformers.Apps().V1().DaemonSets(),
		namespacedKubeInformers.Batch().V1().Jobs(),
		namespacedKubeInformers.Core().V1().ConfigMaps(),
		selfPodInformers.Core().V1().Pods(),
		naming.DefaultScyllaOperatorNodeTuningNamespace,
		podName,
		node.Name,
		node.UID,
		nc.Name,
		nc.UID,
		envtestScyllaDBUtilsImage,
		envtestOperatorImage,
		imagePullSecretNames,
	)
	o.Expect(err).NotTo(o.HaveOccurred())

	ctx, cancel := context.WithCancel(ctx)
	scyllaInformers.Start(ctx.Done())
	namespacedKubeInformers.Start(ctx.Done())
	localNodeScyllaCoreInformers.Start(ctx.Done())
	selfPodInformers.Start(ctx.Done())

	var wg sync.WaitGroup
	wg.Go(func() {
		c.Run(ctx)
	})

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
		scyllaInformers.Shutdown()
		namespacedKubeInformers.Shutdown()
		localNodeScyllaCoreInformers.Shutdown()
		selfPodInformers.Shutdown()
	})
	g.DeferCleanup(stop)

	return stop
}

// waitForTuningJobsImagePullSecrets waits until the node has exactly one Job of each tuning Job type, and the Pod
// template of each has exactly the given image pull secrets.
func waitForTuningJobsImagePullSecrets(ctx context.Context, e *envtest.Environment, nc *scyllav1alpha1.NodeConfig, nodeName string, imagePullSecrets []corev1.LocalObjectReference) {
	g.GinkgoHelper()

	o.Eventually(func(eo o.Gomega, ctx context.Context) {
		jobs, err := e.TypedKubeClient().BatchV1().Jobs(naming.DefaultScyllaOperatorNodeTuningNamespace).List(ctx, metav1.ListOptions{
			LabelSelector: labels.SelectorFromSet(map[string]string{
				naming.NodeConfigNameLabel: nc.Name,
			}).String(),
		})
		eo.Expect(err).NotTo(o.HaveOccurred())

		jobTypes := map[naming.NodeConfigJobType]int{}
		for _, job := range jobs.Items {
			jobTypes[naming.NodeConfigJobType(job.Labels[naming.NodeConfigJobTypeLabel])]++
			eo.Expect(job.Spec.Template.Spec.NodeName).To(o.Equal(nodeName))
			eo.Expect(job.Spec.Template.Spec.ImagePullSecrets).To(o.Equal(imagePullSecrets), "Job %q has different image pull secrets", job.Name)
		}
		eo.Expect(jobTypes).To(o.Equal(map[naming.NodeConfigJobType]int{
			naming.NodeConfigJobTypeNodeSysctls:             1,
			naming.NodeConfigJobTypeNodePerftune:            1,
			naming.NodeConfigJobTypeContainerPerftune:       1,
			naming.NodeConfigJobTypeContainerResourceLimits: 1,
		}), "the tuning Jobs don't match, NodeConfig status conditions: %v", nodeConfigStatusConditions(ctx, e, nc.Name))
	}).WithContext(ctx).WithTimeout(30 * time.Second).WithPolling(100 * time.Millisecond).Should(o.Succeed())
}

// nodeConfigStatusConditions returns the status conditions of the NodeConfig, for failure messages. An error building
// the container Jobs keeps the node Jobs from being created too, and only shows in the status.
func nodeConfigStatusConditions(ctx context.Context, e *envtest.Environment, name string) []metav1.Condition {
	nc, err := e.ScyllaClient().ScyllaV1alpha1().NodeConfigs().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil
	}

	return nc.Status.Conditions.ToMetaV1Conditions()
}

// fakeCRIClient stands in for the node's container runtime.
type fakeCRIClient struct {
	containerStatuses map[string]*cri.ContainerStatus
}

var _ cri.Client = &fakeCRIClient{}

func (c *fakeCRIClient) Inspect(_ context.Context, containerID string) (*cri.ContainerStatus, error) {
	cs, ok := c.containerStatuses[containerID]
	if !ok {
		return nil, fmt.Errorf("container %q not found", containerID)
	}

	return cs, nil
}

func (c *fakeCRIClient) Close() error {
	return nil
}

// fakePodResourcesClient stands in for the kubelet's PodResources API.
type fakePodResourcesClient struct {
	podResources []*podresourcesv1.PodResources
}

var _ kubelet.PodResourcesClient = &fakePodResourcesClient{}

func (c *fakePodResourcesClient) List(_ context.Context) ([]*podresourcesv1.PodResources, error) {
	return c.podResources, nil
}

func (c *fakePodResourcesClient) Close() error {
	return nil
}

// fakeHost stands in for the system of the node.
type fakeHost struct {
	numCPU              int
	ethernetInterfaces  []net.Interface
	hasIrqBalanceConfig bool
}

var _ nodetune.Host = &fakeHost{}

func (h *fakeHost) NumCPU() (int, error) {
	return h.numCPU, nil
}

func (h *fakeHost) OnGKE() bool {
	return false
}

func (h *fakeHost) EvalSymlinks(path string) (string, error) {
	return path, nil
}

func (h *fakeHost) FindEthernetInterfaces() ([]net.Interface, error) {
	return h.ethernetInterfaces, nil
}

func (h *fakeHost) HasIrqBalanceConfig() bool {
	return h.hasIrqBalanceConfig
}
