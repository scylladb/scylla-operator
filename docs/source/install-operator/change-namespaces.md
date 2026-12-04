# Change installation namespaces

ScyllaDB Operator, ScyllaDB Manager and node tuning run in the `scylla-operator`, `scylla-manager` and `scylla-operator-node-tuning` namespaces by default.
This page describes how to move an existing installation to other namespaces.
Your ScyllaDB clusters keep running during the move.

## Node tuning namespace

1. Optionally, create the new namespace yourself, for example to set Pod Security labels or to add an image pull Secret.
   The namespace must allow privileged Pods.
   The Operator creates it when it's missing, and never modifies or deletes an existing one.
1. Set the Operator's `--node-tuning-namespace` argument, or the `nodeTuningNamespace` value of the `scylla-operator` Helm chart.

The Operator recreates the node tuning DaemonSets in the new namespace, which tune the nodes again, and removes them from the previous namespace.
It leaves the previous namespace in place; delete it once it's no longer needed.

:::{caution}
Before rolling back to an Operator version without the `--node-tuning-namespace` argument, set the argument back to `scylla-operator-node-tuning` and wait for the NodeConfigs to become available.
Otherwise, the node tuning DaemonSets keep running in the custom namespace next to the ones the older Operator creates.
:::

## ScyllaDB Manager namespace

Moving ScyllaDB Manager means deploying a new ScyllaDB Manager instance.
Its state, such as task run history, isn't carried over.
The Operator registers your ScyllaDB clusters and creates their tasks in the new instance, with new cluster and task IDs.
Backups taken by the previous instance stay in your object storage, and `sctool backup list --all-clusters` lists them.

1. Install ScyllaDB Manager into the new namespace, as described in [Install ScyllaDB Manager](../deploy-scylladb/install-scylladb-manager.md).
1. Point the Operator at it with the `scyllaDBManagerNamespace` value of the `scylla-operator` Helm chart, or the `--global-scylladb-manager-namespace` argument.
1. Wait until the `ScyllaDBManagerClusterRegistration` and `ScyllaDBManagerTask` objects report `Progressing=False` and `Degraded=False`.
1. Uninstall the previous ScyllaDB Manager instance and delete its namespace.
   Until then, it keeps running the repairs and backups it had scheduled.

## ScyllaDB Operator namespace

Only one Operator can run in a Kubernetes cluster, because its webhook configurations and cluster roles are shared.
Your custom resources and ScyllaDB clusters are kept when you remove the Operator.
While no Operator runs, your clusters keep serving traffic, but changes to them aren't reconciled.

- **Helm**: uninstall the `scylla-operator` release, then install it into the new namespace.
  Helm doesn't remove the CustomResourceDefinitions on uninstall.
- **GitOps**: apply the manifests for the new namespace, as described in [Install into a custom namespace](install-with-gitops.md#install-into-a-custom-namespace), then delete the previous namespace.
  The new manifests bind the Operator's cluster role to the new ServiceAccount, so the previous Operator loses its permissions until you delete it.

Afterwards:

- Set the `scyllaOperatorNamespace` value of the ScyllaDB Manager chart to the new namespace, or update the NetworkPolicy of `deploy/manager.yaml`, so that it admits the Operator.
- Pass the new namespaces to [must-gather](../troubleshoot/collect-debugging-information/must-gather.md) with `--collect-namespaces`.
