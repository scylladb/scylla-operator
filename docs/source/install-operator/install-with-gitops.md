# Install with GitOps

Install ScyllaDB Operator and its dependencies by applying raw manifests from the project repository.
This method works with any GitOps tool (Argo CD, Flux, etc.) or plain `kubectl apply`.

:::{caution}
The manifests in this guide use a rolling tag for the ScyllaDB Operator image.
For production deployments, replace the image reference in all manifests with a pinned version tag or SHA digest.
:::

:::{note}
The manifests install ScyllaDB Operator into the `scylla-operator` namespace.
To use another namespace, see [Install into another namespace](#install-into-another-namespace).
:::

## Prerequisites

- A Kubernetes cluster meeting the [infrastructure requirements](provision-infrastructure/index.md).
- [`kubectl`](https://kubernetes.io/docs/tasks/tools/#kubectl) configured to communicate with the cluster.

## Install cert-manager

ScyllaDB Operator requires [cert-manager](https://cert-manager.io/) for TLS certificate management.
If you already have cert-manager running in your cluster, skip this step.

Install cert-manager:

:::{code-block} console
:substitutions:
kubectl apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/cert-manager.yaml
:::

Wait for cert-manager to become ready:

:::{code-block} console
kubectl wait --for='condition=established' --timeout=60s crd/certificates.cert-manager.io crd/issuers.cert-manager.io
for deploy in cert-manager{,-cainjector,-webhook}; do
    kubectl -n=cert-manager rollout status --timeout=10m deployment.apps/"${deploy}"
done
:::

## Install ScyllaDB Operator

Install the ScyllaDB Operator:

:::{code-block} console
:substitutions:
kubectl -n=scylla-operator apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

To install it into another namespace, follow [Install into another namespace](#install-into-another-namespace) instead of this step.

:::{caution}
The ScyllaDB Operator deployment contains a `SCYLLA_OPERATOR_IMAGE` environment variable that must always match the operator's container image.
If you pin the image to a specific version, update both the `image` field and the `SCYLLA_OPERATOR_IMAGE` value:

```{code-block} yaml
:substitutions:
:linenos:
:emphasize-lines: 5,8
# In deploy/operator.yaml — Deployment scylla-operator
containers:
- name: scylla-operator
  # ...
  image: docker.io/scylladb/scylla-operator:{{latestStableVersion}}
  env:
  - name: SCYLLA_OPERATOR_IMAGE
    value: docker.io/scylladb/scylla-operator:{{latestStableVersion}}
```

The two values must always match.
Using a rolling tag for one and a pinned version for the other causes version skew.
:::

Wait for the operator to become ready:

:::{code-block} console
kubectl wait --for='condition=established' --timeout=60s crd/scyllaclusters.scylla.scylladb.com crd/nodeconfigs.scylla.scylladb.com crd/scyllaoperatorconfigs.scylla.scylladb.com crd/scylladbmonitorings.scylla.scylladb.com
kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/{scylla-operator,webhook-server}
:::

### Install into another namespace

Choose the namespace when you install ScyllaDB Operator.
Moving an existing installation to another namespace isn't supported.
A cluster can run only one ScyllaDB Operator, whatever its namespace.

Download the manifest:

:::{code-block} console
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

In `operator.yaml`, replace `scylla-operator` with your namespace in these places:

- the name of the Namespace
- every `namespace: "scylla-operator"` field
- the DNS name of the webhook Certificate
- the `cert-manager.io/inject-ca-from` annotation of both webhook configurations

Keep the other occurrences of `scylla-operator`, such as object names and labels.
In the example below, `my-scylla-operator` is your namespace, and the highlighted lines are the ones you change:

:::{code-block} yaml
:emphasize-lines: 3,7,10,15,20,26
# Namespace scylla-operator
metadata:
  name: my-scylla-operator
---
# Certificate scylla-operator-serving-cert
metadata:
  namespace: "my-scylla-operator"
spec:
  dnsNames:
  - scylla-operator-webhook.my-scylla-operator.svc
---
# MutatingWebhookConfiguration and ValidatingWebhookConfiguration scylla-operator
metadata:
  annotations:
    cert-manager.io/inject-ca-from: my-scylla-operator/scylla-operator-serving-cert
webhooks:
- clientConfig:
    service:
      name: scylla-operator-webhook
      namespace: "my-scylla-operator"
---
# ClusterRoleBinding scylla-operator
subjects:
- kind: ServiceAccount
  name: scylla-operator
  namespace: "my-scylla-operator"
:::

Apply the edited manifest instead of `deploy/operator.yaml`:

:::{code-block} console
kubectl -n=my-scylla-operator apply --server-side -f=operator.yaml
:::

Then wait for the operator to become ready with the commands above.
In those and in the rest of this documentation, use your namespace instead of `scylla-operator`.

If you install ScyllaDB Manager, let ScyllaDB Operator through its NetworkPolicy, as described in [Install ScyllaDB Manager](../deploy-scylladb/install-scylladb-manager.md#if-scylladb-operator-runs-in-another-namespace).

## Install Prometheus Operator (optional)

Prometheus Operator is required only if you plan to use ScyllaDB monitoring (`ScyllaDBMonitoring` CRD).
If you do not need monitoring, skip this step.

:::{code-block} console
:substitutions:
kubectl apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/prometheus-operator.yaml
:::

:::{code-block} console
kubectl wait --for='condition=established' --timeout=60s crd/prometheuses.monitoring.coreos.com crd/servicemonitors.monitoring.coreos.com
:::

## Next steps

- [Deploy ScyllaDB](../deploy-scylladb/index.md) — choose a platform-specific reference deployment or deploy your first cluster.
