# Container images

This page lists every container image that ScyllaDB Operator and the workloads it manages can pull.
For each one, it shows which Pods run it, in which namespace, how to point it at another registry, and which image pull Secret it uses.
To copy them to a private registry and install from it, see [Air-gapped installation](../install-operator/air-gapped-installation.md).
On OpenShift, the images keep their default references, and pulls go to your registry through image mirror sets and the global pull secret, as described in [Install on OpenShift](../install-operator/install-on-openshift.md).

## Find the exact references

The tables list repositories.
The tags and digests depend on the version you install:

- Every ScyllaDB Operator release lists the default images it uses in {{ '[`assets/config/config.yaml`](https://github.com/{}/blob/{}/assets/config/config.yaml)'.format(repository, revision) }}.
- On a running cluster, the `ScyllaOperatorConfig` status shows the images ScyllaDB Operator uses for tuning, the ScyllaDB node exporter and monitoring:

  ```shell
  kubectl get scyllaoperatorconfig/cluster -o=jsonpath='scyllaDBUtilsImage: {.status.scyllaDBUtilsImage}{"\n"}scyllaDBNodeExporterImage: {.status.scyllaDBNodeExporterImage}{"\n"}grafanaImage: {.status.grafanaImage}{"\n"}bashToolsImage: {.status.bashToolsImage}{"\n"}prometheusVersion: {.status.prometheusVersion}{"\n"}'
  ```

  **Example output:**

  ```console
  scyllaDBUtilsImage: docker.io/scylladb/scylla:2026.3.5@sha256:00e7bba5672ffb85a4c6dbee9f0d772628705e4551295de3776aca8d659468ed
  scyllaDBNodeExporterImage: docker.io/scylladb/scylladb-node-exporter:1.13.1-3@sha256:3e667b2cc4afaf379b0f69a8bd7b95f4a2519f918e361a04608e2dc3f15007c9
  grafanaImage: docker.io/grafana/grafana:13.2.2
  bashToolsImage: registry.access.redhat.com/ubi9/ubi:9.5-1745854298@sha256:f4ebd46d3ba96feb016d798009e1cc2404c3a4ebdac8b2479a2ac053e59f41b4
  prometheusVersion: v3.14.0
  ```

- ScyllaDB and ScyllaDB Manager Agent versions come from your `ScyllaCluster`'s `spec.version` and `spec.agentVersion`.
- Images of the prerequisites are in the manifests you install them from.

## ScyllaDB Operator

ScyllaDB Operator runs its own image in several namespaces.
Wherever it runs, the Pod needs an image pull Secret for the registry that holds the image.

:::{list-table}
:widths: 20 25 15 20 20
:header-rows: 1

* - Image
  - Pods
  - Namespace
  - Point at another registry
  - Image pull Secret
* - `docker.io/scylladb/scylla-operator`
  - ScyllaDB Operator and webhook server
  - `scylla-operator`
  - GitOps: the `image` and the `SCYLLA_OPERATOR_IMAGE` environment variable of the `scylla-operator` Deployment, and the `image` of the `webhook-server` Deployment.
    Helm: `image.repository` and `image.tag`.
    OpenShift: image mirror sets.
  - GitOps: `imagePullSecrets` of both Deployments.
    Helm: `imagePullSecrets`.
    OpenShift: the global pull secret.
* - `docker.io/scylladb/scylla-operator`
  - Sidecar and init containers of ScyllaDB Pods, cleanup Jobs
  - The `ScyllaCluster`'s namespace
  - Follows the ScyllaDB Operator image.
  - `ScyllaCluster` `spec.imagePullSecrets`
* - `docker.io/scylladb/scylla-operator`
  - Node setup DaemonSet, sysctls and rlimits Jobs
  - The [node tuning namespace](../understand/tuning.md#tuning-namespace-and-security), `scylla-operator-node-tuning` by default
  - Follows the ScyllaDB Operator image.
  - `ScyllaOperatorConfig` `spec.nodeTuningImagePullSecrets`
:::

## ScyllaDB

:::{list-table}
:widths: 20 25 15 20 20
:header-rows: 1

* - Image
  - Pods
  - Namespace
  - Point at another registry
  - Image pull Secret
* - `docker.io/scylladb/scylla`
  - ScyllaDB container of ScyllaDB Pods
  - The `ScyllaCluster`'s namespace
  - `ScyllaCluster` `spec.repository` and `spec.version`
  - `ScyllaCluster` `spec.imagePullSecrets`
* - `docker.io/scylladb/scylla-manager-agent`
  - ScyllaDB Manager Agent sidecar of ScyllaDB Pods
  - The `ScyllaCluster`'s namespace
  - `ScyllaCluster` `spec.agentRepository` and `spec.agentVersion`
  - `ScyllaCluster` `spec.imagePullSecrets`
* - `docker.io/scylladb/scylladb-node-exporter`
  - Node exporter sidecar of ScyllaDB Pods, for ScyllaDB 2026.3 and later
  - The `ScyllaCluster`'s namespace
  - `ScyllaOperatorConfig` `spec.scyllaDBNodeExporterImage`
  - `ScyllaCluster` `spec.imagePullSecrets`
* - `docker.io/scylladb/scylla`
  - Node and container perftune Jobs
  - The [node tuning namespace](../understand/tuning.md#tuning-namespace-and-security), `scylla-operator-node-tuning` by default
  - `ScyllaOperatorConfig` `spec.scyllaUtilsImage`
  - `ScyllaOperatorConfig` `spec.nodeTuningImagePullSecrets`
:::

## ScyllaDB Manager

ScyllaDB Manager stores its state in its own `ScyllaCluster`, whose Pods use the images listed under [ScyllaDB](#scylladb) and the ScyllaDB Operator image.

:::{list-table}
:widths: 20 25 15 20 20
:header-rows: 1

* - Image
  - Pods
  - Namespace
  - Point at another registry
  - Image pull Secret
* - `docker.io/scylladb/scylla-manager`
  - ScyllaDB Manager
  - The [ScyllaDB Manager namespace](../understand/manager.md#choose-the-scylladb-manager-namespace), `scylla-manager` by default
  - GitOps: the `image` of the `scylla-manager` Deployment.
    Helm: `image.repository` and `image.tag`.
  - GitOps: `imagePullSecrets` of the `scylla-manager` Deployment.
    Helm: `imagePullSecrets`.
* - `docker.io/scylladb/scylla`, `docker.io/scylladb/scylla-manager-agent`, `docker.io/scylladb/scylla-operator`
  - ScyllaDB Manager's `ScyllaCluster`
  - The [ScyllaDB Manager namespace](../understand/manager.md#choose-the-scylladb-manager-namespace), `scylla-manager` by default
  - GitOps: `spec.repository`, `spec.version`, `spec.agentRepository` and `spec.agentVersion` of the `scylla-manager-cluster` `ScyllaCluster`.
    Helm: `scylla.scyllaImage` and `scylla.agentImage`.
    `docker.io/scylladb/scylla-operator` follows the ScyllaDB Operator image.
  - GitOps: `spec.imagePullSecrets` of the `scylla-manager-cluster` `ScyllaCluster`.
    Helm: `scylla.imagePullSecrets`.
:::

## Monitoring

:::{list-table}
:widths: 20 25 15 20 20
:header-rows: 1

* - Image
  - Pods
  - Namespace
  - Point at another registry
  - Image pull Secret
* - `docker.io/grafana/grafana`
  - Grafana
  - The `ScyllaDBMonitoring`'s namespace
  - `ScyllaOperatorConfig` `spec.unsupportedGrafanaImageOverride`
  - `ScyllaDBMonitoring` `spec.imagePullSecrets`
* - `registry.access.redhat.com/ubi9/ubi`
  - Init container of Grafana
  - The `ScyllaDBMonitoring`'s namespace
  - `ScyllaOperatorConfig` `spec.unsupportedBashToolsImageOverride`
  - `ScyllaDBMonitoring` `spec.imagePullSecrets`
* - `quay.io/prometheus/prometheus`
  - Prometheus, in the `Managed` Prometheus mode
  - The `ScyllaDBMonitoring`'s namespace
  - The `--prometheus-default-base-image` flag of Prometheus Operator.
    The tag is the Prometheus version from the `ScyllaOperatorConfig` status.
  - `ScyllaDBMonitoring` `spec.imagePullSecrets`
* - `quay.io/prometheus-operator/prometheus-config-reloader`
  - Config reloader of Prometheus, in the `Managed` Prometheus mode
  - The `ScyllaDBMonitoring`'s namespace
  - The `--prometheus-config-reloader` flag of Prometheus Operator.
  - `ScyllaDBMonitoring` `spec.imagePullSecrets`
:::

The `--prometheus-config-reloader` flag applies to every `Prometheus` in the Kubernetes cluster, and `--prometheus-default-base-image` to every `Prometheus` that doesn't set its own image.

## Prerequisites

These components aren't managed by ScyllaDB Operator.
The installation guides show how to install them with images from your registry.

:::{list-table}
:widths: 45 25 30
:header-rows: 1

* - Image
  - Component
  - Namespace
* - `quay.io/jetstack/cert-manager-controller`, `quay.io/jetstack/cert-manager-cainjector`, `quay.io/jetstack/cert-manager-webhook`
  - [cert-manager](https://cert-manager.io/docs/)
  - `cert-manager`
* - `quay.io/prometheus-operator/prometheus-operator`
  - [Prometheus Operator](https://prometheus-operator.dev/docs/)
  - `prometheus-operator`
* - `docker.io/scylladb/local-csi-driver`, `registry.k8s.io/sig-storage/csi-node-driver-registrar`, `registry.k8s.io/sig-storage/livenessprobe`, `registry.k8s.io/sig-storage/csi-provisioner`
  - [Local CSI driver](https://github.com/scylladb/local-csi-driver)
  - `local-csi-driver`
:::

## Related pages

- [Air-gapped installation](../install-operator/air-gapped-installation.md)
- [Configure ScyllaDB Operator](../deploy-scylladb/before-you-deploy/configure-operator.md)
