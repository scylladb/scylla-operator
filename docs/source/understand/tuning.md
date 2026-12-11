# Tuning

ScyllaDB performs best when it has dedicated CPUs and is not interrupted by network or disk IRQs.
ScyllaDB Operator implements a two-level performance tuning system — **node-level** and **pod/container-level** — that automatically optimizes both the Kubernetes host and each ScyllaDB container.

Performance tuning is enabled when you create a [NodeConfig](../deploy-scylladb/before-you-deploy/configure-nodes.md) resource that targets your ScyllaDB nodes.

:::{warning}
We recommend testing performance tuning on a pre-production cluster first.
The underlying tuning changes to the host cannot be undone without rebooting the Kubernetes node.
:::

## Node-level tuning

Node-level tuning runs **once per node** when a NodeConfig is created or updated.
It configures the Kubernetes host for optimal ScyllaDB performance.

### What runs

The NodeConfig controller creates a privileged DaemonSet in the [tuning namespace](#tuning-namespace-and-security).
This DaemonSet runs on every node that matches the NodeConfig's placement selectors.
Inside each DaemonSet pod, a controller creates two types of Jobs:

```{list-table}
:header-rows: 1

* - Job type
  - What it does
* - **NodePerftune**
  - Runs the [`perftune.py`](https://github.com/scylladb/seastar/blob/master/scripts/perftune.py) script (from the ScyllaDB utilities image) with `--tune=system --tune-clock`. This tunes kernel parameters, clock settings, network device settings, disk devices, and spreads IRQs across available CPUs.
* - **NodeSysctls**
  - Applies the sysctls specified in the NodeConfig spec (e.g., `fs.aio-max-nr`, `fs.nr_open`, `vm.swappiness`) to the host via `sysctl --load`.
```

Both jobs run as privileged containers with access to the host filesystem.

### Interaction with ScyllaDB startup

Both node-level and container-level tuning **block ScyllaDB startup** via the [ignition](ignition.md) mechanism.
NodeConfigs that have not completed tuning for a given container are added to the blocking list in the per-pod ConfigMap, preventing the ignition signal from being created until all tuning — including node-level — has finished.

## Pod/container-level tuning

Container-level tuning runs **per ScyllaDB pod** on every pod creation or container restart.
It tunes the host specifically for the CPUs assigned to that ScyllaDB container.

### What runs

The same DaemonSet controller that creates node-level jobs also creates container-level jobs for each ScyllaDB pod:

```{list-table}
:header-rows: 1

* - Job type
  - What it does
* - **ContainerPerftune**
  - Runs `perftune.py` with `--tune=net` (and `--tune=disks` when data host paths are configured), setting IRQ affinity masks so that network and disk IRQs are handled by CPUs **not** assigned to the ScyllaDB container. Also configures per-NIC and per-disk settings.
* - **ContainerResourceLimits**
  - Raises OS-level resource limits (such as the maximum number of open file descriptors) for the ScyllaDB process.
```

ContainerPerftune runs only for pods with [Guaranteed QoS class](https://kubernetes.io/docs/concepts/workloads/pods/pod-qos/#guaranteed) — because only Guaranteed pods have pinned CPUs.
ContainerResourceLimits runs for all ScyllaDB pods regardless of QoS class.

### How container-level tuning blocks startup

Container-level tuning **blocks ScyllaDB startup via the [ignition](ignition.md) mechanism**.
The flow works as follows:

1. A ScyllaDB pod starts. Its main container polls for an ignition signal file before starting ScyllaDB.
2. The **NodeConfigPod controller** (running in the Operator deployment) detects the new pod and creates a ConfigMap in the pod's namespace containing:
   - The ScyllaDB container's ID.
   - The list of NodeConfigs matching this pod's node.
   - The list of **blocking NodeConfigs** — those where container-level tuning has not yet completed for this container ID.
3. The DaemonSet controller creates ContainerPerftune and ContainerResourceLimits Jobs for the new container.
4. As each job completes, the NodeConfig status is updated with the tuned container ID.
5. The NodeConfigPod controller re-evaluates and updates the ConfigMap. When no blocking NodeConfigs remain, the ConfigMap's blocking list becomes empty.
6. The **ignition controller** (running inside the ScyllaDB pod) sees the empty blocking list and matching container ID, and creates the ignition signal file.
7. ScyllaDB starts.

If the ScyllaDB container restarts, it gets a new container ID.
The old tuning results no longer apply, and the entire container-level tuning cycle repeats.

## CPU pinning

CPU pinning ensures that ScyllaDB uses dedicated CPU cores without sharing them with other processes.
This is achieved through the cooperation of three components:

1. **Kubelet static CPU manager policy**: The kubelet must be configured with `cpuManagerPolicy: static` so that it assigns exclusive CPUs to containers with Guaranteed QoS class.

2. **Guaranteed QoS class**: The ScyllaDB pod must have CPU and memory requests equal to limits for **all** containers in the pod (including the ScyllaDB Manager Agent sidecar). This makes the pod Guaranteed QoS.

3. **IRQ affinity via perftune**: The ContainerPerftune job reads which CPUs are assigned to the ScyllaDB container (via the kubelet PodResources API) and configures network and disk IRQs to be handled by the **remaining** CPUs on the node — ensuring that IRQ processing does not interrupt ScyllaDB.

:::{caution}
For CPU pinning to work, **all** containers in the ScyllaDB pod must have matching requests and limits.
This includes both the ScyllaDB container (`resources`) and the ScyllaDB Manager Agent (`agentResources`).
If any container lacks matching requests and limits, the pod will not receive Guaranteed QoS class and CPUs will not be pinned.
:::

For a step-by-step guide on configuring CPU pinning, see [CPU Pinning](../deploy-scylladb/before-you-deploy/configure-cpu-pinning.md).

## Tuning namespace and security

All node-level and container-level tuning Jobs run in the tuning namespace, `scylla-operator-node-tuning` unless you [choose another one](#choose-the-tuning-namespace).
The Operator creates this namespace when it starts, before any NodeConfig exists, and recreates it if it's deleted.
Tuning pods are privileged, so the Operator creates the namespace with the `pod-security.kubernetes.io/enforce: privileged` label.
The Operator never changes or deletes an existing namespace, so a Pod Security level set on it by an administrator is kept.
The namespace is only accessible to cluster administrators.

The tuning system uses four dedicated ServiceAccounts with minimal privileges:
- `scylla-node-config` — for the DaemonSet pods.
- `perftune` — for NodePerftune and ContainerPerftune Jobs.
- `sysctls` — for NodeSysctls Jobs.
- `rlimits` — for ContainerResourceLimits Jobs.

The per-pod tuning ConfigMap is created in the **ScyllaDB pod's own namespace** (not the tuning namespace), owned by the pod, and is garbage-collected when the pod is deleted.

### Choose the tuning namespace

The tuning namespace is set by the `--node-tuning-namespace` flag of the `scylla-operator` Deployment, or the `SCYLLA_OPERATOR_NODE_TUNING_NAMESPACE` environment variable, which the flag takes precedence over.
Set it when you install the Operator, as the **Using a custom node tuning namespace** sections of [Install with GitOps](../install-operator/install-with-gitops.md), [Install with Helm](../install-operator/install-with-helm.md) and [Install on OpenShift](../install-operator/install-on-openshift.md) show.

Use a namespace dedicated to tuning, in which only cluster administrators can create Pods.
The tuning ServiceAccounts in it have cluster-wide permissions, so anyone who can create Pods in the namespace can use them.

If you create the namespace yourself, for example to put the Secrets listed in `nodeTuningImagePullSecrets` of the `ScyllaOperatorConfig` in it first, label it with `pod-security.kubernetes.io/enforce: privileged`, or with a Pod Security level that admits privileged Pods.
The Operator doesn't change a namespace that exists.
In a namespace that doesn't admit privileged Pods, tuning never starts, and the NodeConfig doesn't report why.

Keep the setting when you [upgrade the Operator](../upgrade/upgrade-operator.md).
Without it, the Operator moves tuning back to `scylla-operator-node-tuning`, with the caveats of [changing the tuning namespace](#change-the-tuning-namespace).

### Change the tuning namespace

You can move tuning of an existing installation to another namespace.
The Operator doesn't delete the previous namespace: you delete it once tuning runs in the new one.
In the steps below, `<previous-namespace>` is the namespace tuning runs in now, `scylla-operator-node-tuning` unless you changed it before, and `<namespace>` is the new one.

1. Create the new namespace with the privileged Pod Security level:

    ```shell
    kubectl create namespace <namespace>
    kubectl label namespace <namespace> pod-security.kubernetes.io/enforce=privileged
    ```

2. If the `ScyllaOperatorConfig` lists `nodeTuningImagePullSecrets`, create those Secrets in the new namespace.

3. Set the new namespace as described in [Choose the tuning namespace](#choose-the-tuning-namespace), and wait for the Operator to roll out:

    ```shell
    kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/scylla-operator
    ```

4. Wait for the node setup DaemonSets of the previous namespace to roll out in the new one, and then for the NodeConfigs to finish tuning.
    The NodeConfig conditions don't say which namespace they come from, so they only reflect the new namespace once its DaemonSets run:

    ```shell
    for ds in $( kubectl -n=<previous-namespace> get daemonsets -l=app.kubernetes.io/name=scylla-node-config -o=name ); do
      kubectl -n=<namespace> wait --timeout=10m --for=create "${ds}"
      kubectl -n=<namespace> rollout status --timeout=10m "${ds}"
    done
    kubectl wait --timeout=10m --for='condition=Progressing=False' nodeconfigs.scylla.scylladb.com --all
    kubectl wait --timeout=10m --for='condition=Degraded=False' nodeconfigs.scylla.scylladb.com --all
    kubectl wait --timeout=10m --for='condition=Available=True' nodeconfigs.scylla.scylladb.com --all
    ```

5. Delete the previous namespace:

    ```shell
    kubectl delete namespace <previous-namespace>
    ```

:::{caution}
Tuning runs again on every node at the same time, which briefly takes the ScyllaDB Pods out of Ready, so change the namespace in a maintenance window.

Until you delete the previous namespace, the node setup DaemonSets run in both namespaces.
The cluster-wide permissions move to the new namespace, so the Pods in the previous one log errors, and the ones it starts on new nodes restart until the namespace is gone.
A node that is still being set up when you change the namespace can get disk setup from both DaemonSets, which nothing serializes, so don't change the namespace while nodes are being added.
:::
