# Install with GitOps

Install ScyllaDB Operator and its dependencies by applying raw manifests from the project repository.
This method works with any GitOps tool (Argo CD, Flux, etc.) or plain `kubectl apply`.

:::{caution}
The manifests in this guide use a rolling tag for the ScyllaDB Operator image.
For production deployments, replace the image reference in all manifests with a pinned version tag or SHA digest.
:::

:::{tip}
Some steps have collapsed sections that customize the installation: **Using custom ScyllaDB Operator namespace** to install ScyllaDB Operator into a namespace other than `scylla-operator`, **Using custom ScyllaDB Manager namespace** to register ScyllaDB clusters with a ScyllaDB Manager installed into a namespace other than `scylla-manager`, **Using private image registry** to install with images from a private registry, and **Using a custom node tuning namespace** to run node tuning in a namespace other than `scylla-operator-node-tuning`.
Open the sections you need in each step before you run the step's commands.
Each section says whether its commands replace the step's commands or come after them, and the changes of several sections in one step add up.
Choose the namespace of ScyllaDB Operator when you install it: moving an existing installation to another namespace isn't supported.
A cluster can run only one ScyllaDB Operator, whatever its namespace.
:::

## Prerequisites

- A Kubernetes cluster meeting the [infrastructure requirements](provision-infrastructure/index.md).
- [`kubectl`](https://kubernetes.io/docs/tasks/tools/#kubectl) configured to communicate with the cluster.

:::{include} /_snippets/private-registry/prerequisites.md
:relative-docs: ../
:::

## Install cert-manager

ScyllaDB Operator requires [cert-manager](https://cert-manager.io/) for TLS certificate management.
If you already have cert-manager running in your cluster, skip this step.

:::{include} /_snippets/private-registry/cert-manager.md
:relative-docs: ../
:::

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

## Install Prometheus Operator (optional)

Prometheus Operator is required only if you plan to use ScyllaDB monitoring (`ScyllaDBMonitoring` CRD).
Install it before ScyllaDB Operator: ScyllaDB Operator enables monitoring only if the Prometheus Operator CRDs exist when it starts.
If you do not need monitoring, skip this step.

:::{include} /_snippets/private-registry/prometheus-operator.md
:relative-docs: ../
:::

:::{code-block} console
:substitutions:
kubectl apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/prometheus-operator.yaml
:::

:::{code-block} console
kubectl wait --for='condition=established' --timeout=60s crd/prometheuses.monitoring.coreos.com crd/servicemonitors.monitoring.coreos.com
:::

## Install ScyllaDB Operator

::::{collapse} Using custom ScyllaDB Operator namespace

Run these commands instead of applying `deploy/operator.yaml` directly.
If other sections of this step also change `operator.yaml`, make all the changes in one copy of the file and apply it once.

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

Apply the edited manifest:

:::{code-block} console
kubectl -n=my-scylla-operator apply --server-side -f=operator.yaml
:::

In the commands that follow and in the rest of this documentation, use your namespace instead of `scylla-operator`.

::::

::::{collapse} Using custom ScyllaDB Manager namespace

ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace.
To install ScyllaDB Manager into another namespace, run these commands instead of applying `deploy/operator.yaml` directly, so that ScyllaDB Operator registers clusters with ScyllaDB Manager there.
If other sections of this step also change `operator.yaml`, make all the changes in one copy of the file and apply it once.

Download the manifest:

:::{code-block} console
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

In `operator.yaml`, add the `--global-scylladb-manager-namespace` argument with the namespace of ScyllaDB Manager to the `scylla-operator` container of the Deployment `scylla-operator`.
In the example below, `my-scylla-manager` is the namespace of ScyllaDB Manager, and the highlighted line is the one you add:

:::{code-block} yaml
:emphasize-lines: 9
# Deployment scylla-operator
spec:
  template:
    spec:
      containers:
      - name: scylla-operator
        args:
        # ...
        - --global-scylladb-manager-namespace=my-scylla-manager
:::

Apply the edited manifest:

:::{code-block} console
kubectl -n=scylla-operator apply --server-side -f=operator.yaml
:::

If ScyllaDB Operator is already installed, make the change in the manifest you installed it with, and apply that manifest again.
ScyllaDB Operator versions before 1.24 don't have the flag, so on those, make the change when you [upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md).

Keep the flag when you [upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md).

::::

::::{collapse} Using a custom node tuning namespace: ScyllaDB Operator

Run these commands instead of applying `deploy/operator.yaml` directly.
If other sections of this step also change `operator.yaml`, make all the changes in one copy of the file and apply it once.

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

In `operator.yaml`, add the `--node-tuning-namespace` flag to the arguments of the `scylla-operator` container.
The highlighted line is the one you add:

:::{code-block} yaml
:emphasize-lines: 9
# Deployment scylla-operator
spec:
  template:
    spec:
      containers:
      - name: scylla-operator
        args:
        # ...
        - --node-tuning-namespace=<namespace>
:::

Replace `<namespace>` with the namespace for node tuning.
[Choose the tuning namespace](../understand/tuning.md#choose-the-tuning-namespace) says what the namespace needs.

Apply the manifest:

```shell
kubectl -n=scylla-operator apply --server-side -f=operator.yaml
```

Keep the flag when you [upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md).

::::

:::{include} /_snippets/private-registry/scylla-operator-gitops.md
:relative-docs: ../
:::

Install the ScyllaDB Operator:

:::{code-block} console
:substitutions:
kubectl -n=scylla-operator apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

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

:::{include} /_snippets/private-registry/scyllaoperatorconfig.md
:relative-docs: ../
:::

## Next steps

- [Deploy ScyllaDB](../deploy-scylladb/index.md) — choose a platform-specific reference deployment or deploy your first cluster.
