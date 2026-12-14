# Install on OpenShift

This page walks you through installing ScyllaDB Operator and all its dependencies on Red Hat OpenShift using the Operator Lifecycle Manager (OLM) software catalog. If you are running on a generic Kubernetes distribution, see [Install with GitOps](install-with-gitops.md) or [Install with Helm](install-with-helm.md) instead.

ScyllaDB Operator is a Red Hat OpenShift Certified Operator. It is available in the embedded software catalog and can be installed through the OpenShift web console or CLI.

:::{tip}
Some steps have collapsed sections that customize the installation: **Using custom ScyllaDB Operator namespace** to install ScyllaDB Operator into a namespace other than `scylla-operator`, **Using custom ScyllaDB Manager namespace** to register ScyllaDB clusters with a ScyllaDB Manager installed into a namespace other than `scylla-manager`, **Using private image registry** to install with images from a private registry, and **Using a custom node tuning namespace** to run node tuning in a namespace other than `scylla-operator-node-tuning`.
Open the sections you need in each step before you run the step's commands.
With a private registry, ScyllaDB Operator and its workloads keep their default image references: image mirror sets redirect the pulls to your registry, and the global pull secret authenticates them.
Choose the namespace of ScyllaDB Operator when you install it: moving an existing installation to another namespace isn't supported.
A cluster can run only one ScyllaDB Operator, whatever its namespace.
:::

## Prerequisites

- An OpenShift Container Platform cluster meeting the [infrastructure requirements](provision-infrastructure/index.md).
- An account with `cluster-admin` permissions.
- [`kubectl`](https://kubernetes.io/docs/tasks/tools/#kubectl) or [OpenShift CLI (`oc`)](https://docs.redhat.com/en/documentation/red_hat_openshift/4.20/get_started-install_and_use_the_openshift_cli_oc_intro) configured to communicate with the cluster.

:::{include} /_snippets/private-registry/openshift-mirror.md
:relative-docs: ../
:::

::::{collapse} Using private image registry: registry credentials

Image pull Secrets in a Pod's namespace aren't used for the pulls that a mirror set redirects, and the OLM `Subscription` can't add image pull Secrets to the ScyllaDB Operator Deployments.
Add your registry's credentials to the [global cluster pull secret](https://docs.redhat.com/en/documentation/red_hat_openshift/4.20/secure-images_update_global_pull_secret) instead.
Run `read` on its own first, and type your registry password when it waits for it, so the password stays out of your shell history:

```shell
read -rs REGISTRY_PASSWORD
```

Then run:

```shell
(umask 077 && oc get secret/pull-secret -n openshift-config --template='{{index .data ".dockerconfigjson" | base64decode}}' > pull-secret.json)
oc registry login --registry=registry.example.com --auth-basic="<username>:${REGISTRY_PASSWORD}" --to=pull-secret.json
unset REGISTRY_PASSWORD
oc set data secret/pull-secret -n openshift-config --from-file=.dockerconfigjson=pull-secret.json
rm pull-secret.json
```

::::

:::{tip}
All `kubectl` commands in this guide can be executed using the OpenShift CLI (`oc`) instead.
:::

## Install ScyllaDB Operator

ScyllaDB Operator can be installed from the OpenShift software catalog using either the web console or the CLI.

::::::::{tabs}

:::::::{group-tab} Web Console

This procedure follows the generic Operator installation steps outlined in the upstream documentation: [Install from the software catalog by using the web console](https://docs.redhat.com/en/documentation/red_hat_openshift/4.20/extend-olm_installing_from_software_catalog_using_web_console_admin).

::::{collapse} Using custom ScyllaDB Operator namespace

In step 4, select your namespace instead of the recommended **scylla-operator**.

In the commands that follow and in the rest of this documentation, use your namespace instead of `scylla-operator`.

::::

::::{collapse} Using custom ScyllaDB Manager namespace

ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace.
To install ScyllaDB Manager into another namespace, set the `SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE` environment variable of ScyllaDB Operator to it in the `Subscription`, so that ScyllaDB Operator registers clusters with ScyllaDB Manager there.
After step 7, or if ScyllaDB Operator is already installed, edit the `Subscription`:

```shell
kubectl -n=scylla-operator edit subscriptions.operators.coreos.com/scylladb-operator
```

Add the highlighted lines under its `spec`.
If it already has `config.env`, for example with `ROLEARN`, add only the variable to it and keep the others.
In the example below, `my-scylla-manager` is the namespace of ScyllaDB Manager:

```{code-block} yaml
:emphasize-lines: 3,4,5,6
# Subscription scylladb-operator
spec:
  config:
    env:
    - name: SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE
      value: "my-scylla-manager"
```

OLM then adds the variable to the ScyllaDB Operator Deployment, which restarts ScyllaDB Operator with it.
ScyllaDB Operator versions before 1.24 ignore the variable: it takes effect once OLM upgrades ScyllaDB Operator to 1.24 or later.

::::

::::{collapse} Using private image registry: catalog source

In step 2, select ScyllaDB Operator from the `CatalogSource` that oc-mirror generated instead of the **Certified** one.

::::

::::{collapse} Using a custom node tuning namespace: install with the CLI

The web console can't set a custom node tuning namespace when it installs ScyllaDB Operator.
Install with the CLI instead: changing the node tuning namespace of an existing installation isn't supported.

::::

### Procedure

1. Navigate to **Ecosystem** → **Software Catalog**.
2. Search for **ScyllaDB Operator** and select the **Certified** version by setting the **Source** filter to **Certified**, or by verifying that the ScyllaDB Operator tile has the **Certified** tag.
3. Read the description and click **Install**.
4. In the **Install Operator** dialog, configure the installation:
   - For clusters on AWS with Security Token Service (STS): enter the Amazon Resource Name (ARN) of the AWS IAM role for your service account in the role ARN field.
   - Select the **stable** Update Channel.
   - Select the **All namespaces on the cluster** installation mode.
   - Select the Operator recommended installed namespace: **scylla-operator**.
   - Select the **Manual** update approval strategy to manually approve ScyllaDB Operator upgrades when new versions are available.

   :::{caution}
   Always review the [Upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md) guide before approving a new version.
   :::

5. Click **Install**.
6. In the **Install Plan** dialog, review the manual install plan and click **Approve**.
7. Log in to the OpenShift cluster in the terminal. Ensure that `kubectl` is configured to communicate with your cluster.

:::::::

:::::::{group-tab} CLI

This procedure follows the generic Operator installation steps outlined in the upstream documentation: [Install from the software catalog by using the CLI](https://docs.redhat.com/en/documentation/red_hat_openshift/4.20/extend-olm_installing_from_software_catalog_using_cli_admin).

::::{collapse} Using custom ScyllaDB Operator namespace

In steps 3 to 7, use your namespace instead of `scylla-operator`.
That includes the `namespace` fields of the `OperatorGroup` and the `Subscription`, and the `operators.coreos.com/scylladb-operator.scylla-operator` label selector in step 6, which becomes `operators.coreos.com/scylladb-operator.<your-namespace>`.

In the commands that follow and in the rest of this documentation, use your namespace instead of `scylla-operator`.

::::

::::{collapse} Using custom ScyllaDB Manager namespace

ScyllaDB Operator registers clusters with the ScyllaDB Manager in the `scylla-manager` namespace.
To install ScyllaDB Manager into another namespace, set the `SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE` environment variable of ScyllaDB Operator to it in the `Subscription`, so that ScyllaDB Operator registers clusters with ScyllaDB Manager there.

In step 5, add the variable to the `Subscription`: in the AWS STS manifest, add it to `config.env` after `ROLEARN`, and in the generic one, add the highlighted lines under `spec`.
In the example below, `my-scylla-manager` is the namespace of ScyllaDB Manager:

```{code-block} yaml
:emphasize-lines: 4,5,6,7
# Subscription scylladb-operator
spec:
  # ...
  config:
    env:
    - name: SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE
      value: "my-scylla-manager"
```

If ScyllaDB Operator is already installed, add the variable to its `Subscription` instead, and keep the variables that are already in its `config.env`:

```shell
kubectl -n=scylla-operator edit subscriptions.operators.coreos.com/scylladb-operator
```

OLM then adds the variable to the ScyllaDB Operator Deployment, which restarts ScyllaDB Operator with it.
ScyllaDB Operator versions before 1.24 ignore the variable: it takes effect once OLM upgrades ScyllaDB Operator to 1.24 or later.

::::

::::{collapse} Using private image registry: catalog source

In step 5, set `source` in the `Subscription` to the name of the `CatalogSource` that oc-mirror generated instead of `certified-operators`.

::::

::::{collapse} Using a custom node tuning namespace: Subscription

Add the `SCYLLA_OPERATOR_NODE_TUNING_NAMESPACE` environment variable to `spec.config.env` of the `Subscription` in step 5, next to any variables that are already there.
The highlighted lines are the ones you add:

:::{code-block} yaml
:emphasize-lines: 5,6
spec:
  # ...
  config:
    env:
    - name: SCYLLA_OPERATOR_NODE_TUNING_NAMESPACE
      value: "<namespace>"
:::

Replace `<namespace>` with the namespace for node tuning.
[Choose the tuning namespace](../understand/tuning.md#choose-the-tuning-namespace) says what the namespace needs.

::::

### Procedure

1. Log in to the OpenShift cluster in the terminal. Ensure that `kubectl` is configured to communicate with your cluster.

2. Verify that the ScyllaDB Operator package is available:

    ```shell
    kubectl get -n=openshift-marketplace packagemanifest scylladb-operator
    ```

    **Expected output:**

    ```console
    NAME                CATALOG               AGE
    scylladb-operator   Certified Operators   2d22h
    ```

3. Create the `scylla-operator` namespace:

    ```shell
    kubectl create namespace scylla-operator
    ```

4. Create an `OperatorGroup` in the `scylla-operator` namespace:

    ```shell
    kubectl apply --server-side -n=scylla-operator -f=- <<EOF
    apiVersion: operators.coreos.com/v1
    kind: OperatorGroup
    metadata:
      name: scylladb-operator
      namespace: scylla-operator
    EOF
    ```

5. Create a `Subscription` to install ScyllaDB Operator.

    Clusters on cloud providers with token-based authentication require additional fields in the `Subscription` config section. Apply the appropriate manifest based on your environment:

    :::::{tabs}
    ::::{group-tab} AWS STS

    If the cluster uses AWS Security Token Service (STS), include the role ARN in the `Subscription` manifest:

    :::{code-block} shell
    :substitutions:
    kubectl apply --server-side -n=scylla-operator -f=- <<EOF
    apiVersion: operators.coreos.com/v1alpha1
    kind: Subscription
    metadata:
      name: scylladb-operator
      namespace: scylla-operator
    spec:
      channel: stable
      installPlanApproval: Manual
      name: scylladb-operator
      source: certified-operators
      sourceNamespace: openshift-marketplace
      startingCSV: scylladb-operator.{{latestStableRelease}}
      config:
        env:
        - name: ROLEARN
          value: "<role_arn>"
    EOF
    :::

    Replace `<role_arn>` with the ARN of the AWS IAM role for your service account.

    ::::

    ::::{group-tab} Generic

    :::{code-block} shell
    :substitutions:
    kubectl apply --server-side -n=scylla-operator -f=- <<EOF
    apiVersion: operators.coreos.com/v1alpha1
    kind: Subscription
    metadata:
      name: scylladb-operator
      namespace: scylla-operator
    spec:
      channel: stable
      installPlanApproval: Manual
      name: scylladb-operator
      source: certified-operators
      sourceNamespace: openshift-marketplace
      startingCSV: scylladb-operator.{{latestStableRelease}}
    EOF
    :::

    ::::
    :::::

6. Locate, review, and approve the generated `InstallPlan`:

    ```shell
    kubectl -n=scylla-operator get installplan -l=operators.coreos.com/scylladb-operator.scylla-operator=""
    ```

    **Example expected output:**

    :::{code-block} console
    :substitutions:
    NAME            CSV                                    APPROVAL   APPROVED
    install-tw6bv   scylladb-operator.{{latestStableRelease}}   Manual     false
    :::

    Review the `InstallPlan`:

    ```shell
    kubectl -n=scylla-operator describe installplan <install-plan-name>
    ```

    Approve it to start the installation:

    ```shell
    kubectl -n=scylla-operator patch installplan --type=merge -p='{"spec":{"approved":true}}' <install-plan-name>
    ```

    **Example expected output:**

    ```console
    installplan.operators.coreos.com/install-tw6bv patched
    ```

7. Wait for the `ClusterServiceVersion` to reach `Succeeded` phase:

    :::{code-block} shell
    :substitutions:
    kubectl -n=scylla-operator wait --for=create --timeout=10m csv/scylladb-operator.{{latestStableRelease}}
    kubectl -n=scylla-operator wait --timeout=5m --for=jsonpath='{.status.phase}'=Succeeded clusterserviceversions.operators.coreos.com/scylladb-operator.{{latestStableRelease}}
    :::

    **Expected output:**

    :::{code-block} console
    :substitutions:
    clusterserviceversion.operators.coreos.com/scylladb-operator.{{latestStableRelease}} condition met
    clusterserviceversion.operators.coreos.com/scylladb-operator.{{latestStableRelease}} condition met
    :::

:::::::
::::::::

### Verify the installation

Wait for CRDs to propagate to all API servers:

```shell
kubectl wait --for='condition=established' --timeout=60s \
  crd/scyllaclusters.scylla.scylladb.com \
  crd/nodeconfigs.scylla.scylladb.com \
  crd/scyllaoperatorconfigs.scylla.scylladb.com \
  crd/scylladbmonitorings.scylla.scylladb.com
```

**Expected output:**

```console
customresourcedefinition.apiextensions.k8s.io/scyllaclusters.scylla.scylladb.com condition met
customresourcedefinition.apiextensions.k8s.io/nodeconfigs.scylla.scylladb.com condition met
customresourcedefinition.apiextensions.k8s.io/scyllaoperatorconfigs.scylla.scylladb.com condition met
customresourcedefinition.apiextensions.k8s.io/scylladbmonitorings.scylla.scylladb.com condition met
```

Wait for ScyllaDB Operator and webhook server Deployments:

```shell
kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/scylla-operator
kubectl -n=scylla-operator rollout status --timeout=10m deployment.apps/webhook-server
```

**Expected output:**

```console
deployment "scylla-operator" successfully rolled out
deployment "webhook-server" successfully rolled out
```

## Next steps

- [Deploy ScyllaDB](../deploy-scylladb/index.md) — choose a platform-specific reference deployment or deploy your first cluster.

## Related pages

- [Install with GitOps](install-with-gitops.md) — alternative installation path using manifests (generic Kubernetes).
- [Install with Helm](install-with-helm.md) — alternative installation path using Helm charts.
- [Upgrade ScyllaDB Operator](../upgrade/upgrade-operator.md) — version-specific upgrade steps.
