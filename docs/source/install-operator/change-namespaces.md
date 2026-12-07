# Change installation namespaces

ScyllaDB Operator, ScyllaDB Manager and node tuning run in the `scylla-operator`, `scylla-manager` and `scylla-operator-node-tuning` namespaces by default.
You choose other namespaces when you install them, as described in [Install with GitOps](install-with-gitops.md#install-into-a-custom-namespace), [Install with Helm](install-with-helm.md) and [Install ScyllaDB Manager](../deploy-scylladb/install-scylladb-manager.md).

Only the node tuning namespace can be changed on an existing installation.
Moving ScyllaDB Operator or ScyllaDB Manager to another namespace isn't supported.
Neither is rolling back to an Operator version without these settings while you use custom namespaces.

## Node tuning namespace

1. Optionally, create the new namespace yourself, for example to set Pod Security labels.
   It must allow privileged Pods.
   The Operator creates it when it's missing, and never modifies or deletes an existing one.
1. Set the Operator's `--node-tuning-namespace` argument, or the `nodeTuningNamespace` value of the `scylla-operator` Helm chart.
1. Wait until your NodeConfigs report `Available=True` and `Degraded=False`.
1. Delete the previous namespace.

Tuning runs again on every node, and ScyllaDB Pods on tuned nodes may briefly report not ready.

The Operator doesn't clean up the previous namespace, so node setup runs in both namespaces until you delete it.
Delete it as soon as the NodeConfigs are available.
