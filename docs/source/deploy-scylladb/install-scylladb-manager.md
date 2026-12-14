# Install ScyllaDB Manager

[ScyllaDB Manager](https://manager.docs.scylladb.com/) provides automated repair and backup scheduling for ScyllaDB clusters.
With Manager installed, ScyllaDB Operator can:

- **Schedule backups** — automatically snapshot your data and upload it to object storage.
- **Schedule repairs** — run automated anti-entropy repairs to keep data consistent across replicas.
- **Restore from backup** — recover a ScyllaDB cluster from a previously created backup snapshot.
  See [Restore from backup](../operate/restore-from-backup.md).

For details on how Manager integrates with the Operator, see [ScyllaDB Manager](../understand/manager.md).

:::{tip}
The **Install ScyllaDB Manager** step has collapsed sections that customize the installation: **Using custom ScyllaDB Manager namespace** to install ScyllaDB Manager into a namespace other than `scylla-manager`, **Using custom ScyllaDB Operator namespace** for a ScyllaDB Operator installed into a namespace other than `scylla-operator`, and **Using private image registry** to install with images from a private registry.
Open the sections you need before you run the step's commands.
Each section says whether its commands replace the step's commands or come after them, and the changes of several sections add up.
Choose the namespace of ScyllaDB Manager when you install it: moving ScyllaDB Manager to another namespace means [replacing it](../understand/manager.md#choose-the-scylladb-manager-namespace).
:::

## Prerequisites

- ScyllaDB Operator installed and running.
  See [Install with Helm](../install-operator/install-with-helm.md) or [Install with GitOps](../install-operator/install-with-gitops.md).
- Nodes configured with the local CSI driver installed.
  Manager deploys a small internal ScyllaCluster that uses the storage class provided by the local CSI driver.
  See [Configure nodes](before-you-deploy/configure-nodes.md).

## Install ScyllaDB Manager

ScyllaDB Manager deploys into the `scylla-manager` namespace by default.
It runs a small internal ScyllaCluster for its own state.

:::{note}
The Operator connects to Manager through the `scylla-manager` Service in Manager's namespace and registers clusters with Manager only while that Service exists.
:::

::::::::{tabs}
:::::::{tab} GitOps (manifests)

::::{collapse} Using custom ScyllaDB Manager namespace

Run these commands instead of applying `deploy/manager.yaml` directly.
If other sections of this step also change `manager.yaml`, make all the changes in one copy of the file and apply it once.

Download the manifest:

```{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
```

In `manager.yaml`, replace `scylla-manager` with your namespace in these places:

- the name of the Namespace
- every `namespace` field, including the unquoted one of the ScyllaCluster `scylla-manager-cluster`
- the first namespace selector of the NetworkPolicy `scylla-manager-and-scylla-operator-to-scylla-pod`, which admits ScyllaDB Manager

Keep the other occurrences of `scylla-manager`, such as object names, labels and the database host in the ConfigMap.
[Choose the ScyllaDB Manager namespace](../understand/manager.md#choose-the-scylladb-manager-namespace) says what the namespace needs.
In the example below, `my-scylla-manager` is your namespace, and the highlighted lines are the ones you change:

```{code-block} yaml
:emphasize-lines: 3,7,15
# Namespace scylla-manager
metadata:
  name: my-scylla-manager
---
# ConfigMap, NetworkPolicy, Service, ServiceAccount, Deployment and ScyllaCluster
metadata:
  namespace: "my-scylla-manager"
---
# NetworkPolicy scylla-manager-and-scylla-operator-to-scylla-pod
spec:
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: "my-scylla-manager"
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: "scylla-operator"
```

Apply the edited manifest:

```shell
kubectl -n=my-scylla-manager apply --server-side -f=manager.yaml
```

In the commands that follow and in the rest of this documentation, use your namespace where they use the `scylla-manager` namespace, for example in `-n=scylla-manager`.
ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace unless you tell it otherwise.
Open the **Using custom ScyllaDB Manager namespace** section of the guide you installed ScyllaDB Operator with, [GitOps](../install-operator/install-with-gitops.md), [Helm](../install-operator/install-with-helm.md) or [OpenShift](../install-operator/install-on-openshift.md), and make its change if you haven't yet.

::::

::::{collapse} Using custom ScyllaDB Operator namespace

ScyllaDB Manager's internal ScyllaCluster is guarded by a NetworkPolicy that admits connections from the `scylla-manager` and `scylla-operator` namespaces only.
Run these commands instead of applying `deploy/manager.yaml` directly, so that the NetworkPolicy admits ScyllaDB Operator from its namespace.
If other sections of this step also change `manager.yaml`, make all the changes in one copy of the file and apply it once.

Download the manifest:

```{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
```

In `manager.yaml`, replace `scylla-operator` with the namespace of ScyllaDB Operator in the NetworkPolicy `scylla-manager-and-scylla-operator-to-scylla-pod`.
In the example below, `my-scylla-operator` is the namespace of ScyllaDB Operator, and the highlighted line is the one you change:

```{code-block} yaml
:emphasize-lines: 10
# NetworkPolicy scylla-manager-and-scylla-operator-to-scylla-pod
spec:
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: scylla-manager
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: "my-scylla-operator"
```

Apply the edited manifest:

```shell
kubectl -n=scylla-manager apply --server-side -f=manager.yaml
```

::::

:::{include} /_snippets/private-registry/scylla-manager-gitops.md
:relative-docs: ../
:::

Apply the manifest:

```{code-block} shell
:substitutions:
kubectl -n=scylla-manager apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
```

:::::::

:::::::{tab} Helm

::::{collapse} Using custom ScyllaDB Manager namespace

The chart installs ScyllaDB Manager into the namespace of the release.
Pass your namespace to `--namespace` instead of `scylla-manager` in the `helm install` command below.
[Choose the ScyllaDB Manager namespace](../understand/manager.md#choose-the-scylladb-manager-namespace) says what the namespace needs.
In the example below, `my-scylla-manager` is your namespace:

```shell
helm install scylla-manager scylla/scylla-manager \
  --create-namespace \
  --namespace my-scylla-manager
```

In the commands that follow and in the rest of this documentation, use your namespace where they use the `scylla-manager` namespace, for example in `-n=scylla-manager`.
ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace unless you tell it otherwise.
Open the **Using custom ScyllaDB Manager namespace** section of the guide you installed ScyllaDB Operator with, [GitOps](../install-operator/install-with-gitops.md), [Helm](../install-operator/install-with-helm.md) or [OpenShift](../install-operator/install-on-openshift.md), and make its change if you haven't yet.

::::

::::{collapse} Using custom ScyllaDB Operator namespace

ScyllaDB Manager's internal ScyllaCluster is guarded by a NetworkPolicy that admits connections from the `scylla-manager` and `scylla-operator` namespaces only.
Set the chart's `scyllaOperatorNamespace` value to the namespace of ScyllaDB Operator, so that the NetworkPolicy admits it.

Put the value in a values file, so that you can pass it to `helm upgrade` too:

```shell
cat > my-manager-values.yaml <<EOF
scyllaOperatorNamespace: "my-scylla-operator"
EOF
```

Replace `my-scylla-operator` with the namespace of ScyllaDB Operator, and add `--values my-manager-values.yaml` to the `helm install` command below.
If other sections of this step also create a values file, put all the values in one file and install the chart with it once.

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Manager.

::::

::::::{collapse} Using private image registry: ScyllaDB Manager

:::::{tabs}

::::{group-tab} Image pull Secrets

Run these commands instead of the `helm install` command below.

Create the `scylla-manager` namespace and the image pull Secret in it, so the Secret is there when the ScyllaDB Manager Pods start:

```shell
kubectl create namespace scylla-manager
kubectl -n=scylla-manager create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Create a values file that points the ScyllaDB Manager image and the images of its `ScyllaCluster` at your registry, and references the Secret in both:

```shell
cat > my-manager-values.yaml <<EOF
image:
  # The chart adds "/scylla-manager" to the repository.
  repository: registry.example.com/scylladb
imagePullSecrets:
- name: scylladb-registry
scylla:
  scyllaImage:
    repository: registry.example.com/scylladb/scylla
  agentImage:
    repository: registry.example.com/scylladb/scylla-manager-agent
  imagePullSecrets:
  - name: scylladb-registry
EOF
```

Replace `registry.example.com` with your registry, and install the chart of this version with the values file:

:::{code-block} shell
:substitutions:
helm install scylla-manager scylla/scylla-manager \
  --version {{latestStableRelease}} \
  --namespace scylla-manager \
  --values my-manager-values.yaml
:::

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Manager.

::::

::::{group-tab} Node credentials

Run these commands instead of the `helm install` command below.

Create a values file that points the ScyllaDB Manager image and the images of its `ScyllaCluster` at your registry:

```shell
cat > my-manager-values.yaml <<EOF
image:
  # The chart adds "/scylla-manager" to the repository.
  repository: registry.example.com/scylladb
scylla:
  scyllaImage:
    repository: registry.example.com/scylladb/scylla
  agentImage:
    repository: registry.example.com/scylladb/scylla-manager-agent
EOF
```

Replace `registry.example.com` with your registry, and install the chart of this version with the values file:

:::{code-block} shell
:substitutions:
helm install scylla-manager scylla/scylla-manager \
  --version {{latestStableRelease}} \
  --create-namespace \
  --namespace scylla-manager \
  --values my-manager-values.yaml
:::

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Manager.

::::

::::{group-tab} OpenShift

Install the chart with the command below: the image mirror sets redirect the pulls.

::::

:::::

::::::

Install the Helm chart:

```shell
helm install scylla-manager scylla/scylla-manager \
  --create-namespace \
  --namespace scylla-manager
```

:::::::
::::::::

Wait for Manager to become available:

```shell
kubectl -n=scylla-manager rollout status --timeout=10m deployment.apps/scylla-manager
```

## Verify the installation

Check that the Manager Pod is running:

```shell
kubectl -n=scylla-manager get pods
```

You should see the `scylla-manager` Deployment Pod and one or more Pods for the internal Manager ScyllaCluster.

## Next steps

- [ScyllaDB Manager](../understand/manager.md) — understand Manager architecture, task synchronization, and security.
