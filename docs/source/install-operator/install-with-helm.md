# Install with Helm

This page walks you through installing ScyllaDB Operator and its dependencies using Helm charts. If you prefer applying raw manifests, see [Install with GitOps](install-with-gitops.md). For Red Hat OpenShift, see [Install on OpenShift](install-on-openshift.md).

:::{note}
The Helm installation path supports single-datacenter deployments only.
For multi-datacenter ScyllaDB clusters, use the [GitOps installation path](install-with-gitops.md).
:::

:::{warning}
Helm does not support managing CustomResourceDefinition resources ([helm#5871](https://github.com/helm/helm/issues/5871), [helm#7735](https://github.com/helm/helm/issues/7735)). Helm only creates CRDs on the first install and **never updates them**. You must update CRDs manually with every Operator upgrade. For this reason, the [Install with GitOps](install-with-gitops.md) path provides a more consistent experience.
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
- [Helm 3+](https://helm.sh/docs/intro/install/) installed.

:::{include} /_snippets/private-registry/prerequisites.md
:relative-docs: ../
:::

## Add the Helm chart repository

```shell
helm repo add scylla https://scylla-operator-charts.storage.googleapis.com/stable
helm repo update
```

Verify the charts are available:

```shell
helm search repo scylla
```

**Expected output:** At least three charts: `scylla/scylla-operator`, `scylla/scylla-manager`, `scylla/scylla`.

## Install cert-manager

cert-manager provisions the TLS certificate for ScyllaDB Operator's webhook server. If you already have cert-manager installed in your cluster, skip this step. If you want to provide your own webhook certificate, set `webhook.createSelfSignedCertificate: false` and provide `webhook.certificateSecretName` when installing the Operator chart.

:::{include} /_snippets/private-registry/cert-manager.md
:relative-docs: ../
:::

You can install cert-manager using the bundled manifest:

:::{code-block} shell
:substitutions:
kubectl apply --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/cert-manager.yaml
:::

Or follow the [upstream cert-manager installation instructions](https://cert-manager.io/docs/installation/).

Wait for cert-manager to become available:

```shell
kubectl wait -n=cert-manager --for='condition=ready' pod -l app=cert-manager --timeout=60s
kubectl wait -n=cert-manager --for='condition=ready' pod -l app=cainjector --timeout=60s
kubectl wait -n=cert-manager --for='condition=ready' pod -l app=webhook --timeout=60s
```

## Install Prometheus Operator (optional)

Prometheus Operator is required only if you plan to use ScyllaDB monitoring (`ScyllaDBMonitoring` CRD).
Install it before ScyllaDB Operator: ScyllaDB Operator enables monitoring only if the Prometheus Operator CRDs exist when it starts.
If you do not need monitoring, skip this step.

:::{include} /_snippets/private-registry/prometheus-operator.md
:relative-docs: ../
:::

:::{code-block} shell
:substitutions:
kubectl apply -n=prometheus-operator --server-side -f=https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/prometheus-operator.yaml
:::

```shell
kubectl -n=prometheus-operator rollout status --timeout=10m deployment.apps/prometheus-operator
kubectl wait --for='condition=established' --timeout=60s crd/prometheuses.monitoring.coreos.com crd/servicemonitors.monitoring.coreos.com
```

## Install ScyllaDB Operator

::::{collapse} Using custom ScyllaDB Operator namespace

The chart installs ScyllaDB Operator into the namespace of the release.
Pass your namespace to `--namespace` instead of `scylla-operator` in the `helm install` commands below.
In the example below, `my-scylla-operator` is your namespace:

```shell
helm install scylla-operator scylla/scylla-operator \
  --create-namespace \
  --namespace my-scylla-operator
```

In the commands that follow and in the rest of this documentation, use your namespace instead of `scylla-operator`.

::::

::::{collapse} Using custom ScyllaDB Manager namespace

ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace.
To install ScyllaDB Manager into another namespace, set the chart's `scyllaDBManagerNamespace` value to it, so that ScyllaDB Operator registers clusters with ScyllaDB Manager there.

Put the value in a values file, so that you can pass it to `helm upgrade` too:

```shell
cat > my-operator-values.yaml <<EOF
scyllaDBManagerNamespace: "my-scylla-manager"
EOF
```

Replace `my-scylla-manager` with the namespace of ScyllaDB Manager, and add `--values my-operator-values.yaml` to the `helm install` command below.
If other sections of this step also create a values file, put all the values in one file and install the chart with it once.

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Operator.

If ScyllaDB Operator is already installed, add the line to the values file you installed it with, or create the file if you installed it without one.
Then pass the file to `helm upgrade` with the version of the chart you run, and with the name and namespace of your release.
`--reuse-values` keeps the values the release already has:

```shell
helm upgrade --version <version> --namespace <release_namespace> <release_name> scylla/scylla-operator --reuse-values --values my-operator-values.yaml
```

Charts before 1.24 don't have the value, so with those, make the change when you [upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md).

::::

::::{collapse} Using a custom node tuning namespace: ScyllaDB Operator

Run these commands instead of the `helm install` commands below.
If other sections of this step also create a values file, put all the values in one file and install the chart with it once.

Create a values file that sets the node tuning namespace:

```shell
cat > my-operator-values.yaml <<EOF
nodeTuningNamespace: "<namespace>"
EOF
```

Replace `<namespace>` with the namespace for node tuning.
[Choose the tuning namespace](../understand/tuning.md#choose-the-tuning-namespace) says what the namespace needs.

Install the chart with the values file:

```shell
helm install scylla-operator scylla/scylla-operator \
  --create-namespace \
  --namespace scylla-operator \
  --values my-operator-values.yaml
```

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Operator.

::::

::::::{collapse} Using private image registry: ScyllaDB Operator

Run these commands instead of the `helm install` commands below.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the `scylla-operator` namespace and the image pull Secret in it, so the Secret is there when the ScyllaDB Operator Pods start:

```shell
kubectl create namespace scylla-operator
kubectl -n=scylla-operator create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Create a values file that points the ScyllaDB Operator image at your registry and references the Secret:

:::{code-block} shell
:substitutions:
cat > my-operator-values.yaml <<EOF
image:
  # The chart adds "/scylla-operator" to the repository.
  repository: registry.example.com/scylladb
  tag: {{latestStableVersion}}
imagePullSecrets:
- name: scylladb-registry
EOF
:::

Replace `registry.example.com` with your registry, and install the chart of this version with the values file:

:::{code-block} shell
:substitutions:
helm install scylla-operator scylla/scylla-operator \
  --version {{latestStableRelease}} \
  --namespace scylla-operator \
  --values my-operator-values.yaml
:::

::::

::::{group-tab} Node credentials

Create a values file that points the ScyllaDB Operator image at your registry:

:::{code-block} shell
:substitutions:
cat > my-operator-values.yaml <<EOF
image:
  # The chart adds "/scylla-operator" to the repository.
  repository: registry.example.com/scylladb
  tag: {{latestStableVersion}}
EOF
:::

Replace `registry.example.com` with your registry, and install the chart of this version with the values file:

:::{code-block} shell
:substitutions:
helm install scylla-operator scylla/scylla-operator \
  --version {{latestStableRelease}} \
  --create-namespace \
  --namespace scylla-operator \
  --values my-operator-values.yaml
:::

::::

:::::

Keep the values file: you pass it to `helm upgrade` when you upgrade ScyllaDB Operator.

::::::

```shell
helm install scylla-operator scylla/scylla-operator \
  --create-namespace \
  --namespace scylla-operator
```

To customize the deployment (image, resources, replicas, log level), create a values file and pass it with `--values`:

```shell
helm install scylla-operator scylla/scylla-operator \
  --create-namespace \
  --namespace scylla-operator \
  --values my-operator-values.yaml
```

See the chart's {{ '[values.yaml](https://raw.githubusercontent.com/{}/{}/helm/scylla-operator/values.yaml)'.format(repository, revision) }} for all available options.

Wait for ScyllaDB Operator to become available:

```shell
kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/scylla-operator
kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/webhook-server
```

**Expected output:** Both Deployments report `successfully rolled out`.

:::{include} /_snippets/private-registry/scyllaoperatorconfig.md
:relative-docs: ../
:::

## Next steps

- [Deploy ScyllaDB](../deploy-scylladb/index.md) — choose a platform-specific reference deployment or deploy your first cluster.

## Clean up

To remove the Helm releases:

```shell
helm uninstall scylla -n scylla
helm uninstall scylla-manager -n scylla-manager
helm uninstall scylla-operator -n scylla-operator
```

:::{note}
Helm uninstall does not remove CRDs. To fully clean up, delete the CRDs manually after uninstalling:

```shell
kubectl delete crd scyllaclusters.scylla.scylladb.com nodeconfigs.scylla.scylladb.com scyllaoperatorconfigs.scylla.scylladb.com scylladbmonitorings.scylla.scylladb.com
```
:::

## Related pages

- [Prerequisites](index.md) — Kubernetes version requirements and platform-specific setup.
- [Install with GitOps](install-with-gitops.md) — alternative installation path using manifests.
- [Install on OpenShift](install-on-openshift.md) — installation path for Red Hat OpenShift via OLM.
