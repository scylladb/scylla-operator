# Install ScyllaDB Manager

[ScyllaDB Manager](https://manager.docs.scylladb.com/) provides automated repair and backup scheduling for ScyllaDB clusters.
With Manager installed, ScyllaDB Operator can:

- **Schedule backups** — automatically snapshot your data and upload it to object storage.
- **Schedule repairs** — run automated anti-entropy repairs to keep data consistent across replicas.
- **Restore from backup** — recover a ScyllaDB cluster from a previously created backup snapshot.
  See [Restore from backup](../operate/restore-from-backup.md).

For details on how Manager integrates with the Operator, see [ScyllaDB Manager](../understand/manager.md).

## Prerequisites

- ScyllaDB Operator installed and running.
  See [Install with Helm](../install-operator/install-with-helm.md) or [Install with GitOps](../install-operator/install-with-gitops.md).
- Nodes configured with the local CSI driver installed.
  Manager deploys a small internal ScyllaCluster that uses the storage class provided by the local CSI driver.
  See [Configure nodes](before-you-deploy/configure-nodes.md).

## Install ScyllaDB Manager

ScyllaDB Manager deploys into the `scylla-manager` namespace.
It runs a small internal ScyllaCluster for its own state.

:::{note}
ScyllaDB Manager must be installed in the `scylla-manager` namespace.
The Operator connects to Manager through the `scylla-manager` Service in this namespace and registers clusters with Manager only while that Service exists.
:::

::::{tabs}
:::{tab} GitOps (manifests)

Apply the manifest:

```{code-block} shell
:substitutions:
kubectl -n=scylla-manager apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
```

:::

:::{tab} Helm

Install the Helm chart:

```shell
helm install scylla-manager scylla/scylla-manager \
  --create-namespace \
  --namespace scylla-manager
```

:::
::::

### If ScyllaDB Operator runs in another namespace

ScyllaDB Manager's internal ScyllaCluster is guarded by a NetworkPolicy that admits connections from the `scylla-manager` and `scylla-operator` namespaces only.
If ScyllaDB Operator runs in another namespace, follow the steps below instead of the ones above, so that the NetworkPolicy admits it.
In the examples below, `my-scylla-operator` is the namespace of ScyllaDB Operator.

::::{tabs}
:::{tab} GitOps (manifests)

Download the manifest:

```{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
```

In `manager.yaml`, replace `scylla-operator` with the namespace of ScyllaDB Operator in the NetworkPolicy `scylla-manager-and-scylla-operator-to-scylla-pod`.
The highlighted line is the one you change:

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

Apply the edited manifest instead of `deploy/manager.yaml`:

```shell
kubectl -n=scylla-manager apply --server-side -f=manager.yaml
```

:::

:::{tab} Helm

Set the chart's `scyllaOperatorNamespace` value to the namespace of ScyllaDB Operator:

```shell
helm install scylla-manager scylla/scylla-manager \
  --create-namespace \
  --namespace scylla-manager \
  --set scyllaOperatorNamespace=my-scylla-operator
```

:::
::::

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
