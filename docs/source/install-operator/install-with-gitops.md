# Install with GitOps

Install ScyllaDB Operator and its dependencies by applying raw manifests from the project repository.
This method works with any GitOps tool (Argo CD, Flux, etc.) or plain `kubectl apply`.

:::{caution}
The manifests in this guide use a rolling tag for the ScyllaDB Operator image.
For production deployments, replace the image reference in all manifests with a pinned version tag or SHA digest.
:::

:::{note}
ScyllaDB Operator must run in the `scylla-operator` namespace.
:::

:::{tip}
Some steps have collapsed sections that customize the installation: **Using private image registry** to install with images from a private registry, and **Using a custom node tuning namespace** to run node tuning in a namespace other than `scylla-operator-node-tuning`.
Open the sections you need in each step before you run the step's commands.
Each section says whether its commands replace the step's commands or come after them, and the changes of several sections in one step add up.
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
