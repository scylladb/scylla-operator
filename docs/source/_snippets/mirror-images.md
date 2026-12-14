Copy the images with [`skopeo`](https://github.com/podman-container-tools/skopeo).
The commands below copy the default images of this version of ScyllaDB Operator, grouped by the component that uses them.
Set `REGISTRY` to your registry, and leave out the groups of the components you don't install:

:::{code-block} shell
:substitutions:
REGISTRY=registry.example.com

# Log in to your registry, if it needs credentials to push.
skopeo login "${REGISTRY}"

# mirror <source image> <repository:tag in your registry>
mirror() { skopeo copy --all --preserve-digests --remove-signatures "docker://${1}" "docker://${REGISTRY}/${2}"; }

# ScyllaDB Operator
mirror docker.io/scylladb/scylla-operator:{{latestStableVersion}} scylladb/scylla-operator:{{latestStableVersion}}

# cert-manager
mirror quay.io/jetstack/cert-manager-cainjector:v{{certManagerVersion}} jetstack/cert-manager-cainjector:v{{certManagerVersion}}
mirror quay.io/jetstack/cert-manager-controller:v{{certManagerVersion}} jetstack/cert-manager-controller:v{{certManagerVersion}}
mirror quay.io/jetstack/cert-manager-webhook:v{{certManagerVersion}} jetstack/cert-manager-webhook:v{{certManagerVersion}}

# ScyllaDB clusters and node tuning
mirror docker.io/scylladb/scylla@{{scyllaDBUtilsImageDigest}} scylladb/scylla:{{scyllaDBUtilsImageTag}}
mirror docker.io/scylladb/scylla-manager-agent@{{scyllaDBManagerAgentImageDigest}} scylladb/scylla-manager-agent:{{agentVersion}}
mirror docker.io/scylladb/scylladb-node-exporter@{{scyllaDBNodeExporterImageDigest}} scylladb/scylladb-node-exporter:{{scyllaDBNodeExporterImageTag}}

# Local CSI driver
mirror docker.io/scylladb/local-csi-driver@{{localCSIDriverImageDigest}} scylladb/local-csi-driver:{{localCSIDriverImageTag}}
mirror registry.k8s.io/sig-storage/csi-node-driver-registrar@{{csiNodeDriverRegistrarImageDigest}} sig-storage/csi-node-driver-registrar:{{csiNodeDriverRegistrarImageTag}}
mirror registry.k8s.io/sig-storage/livenessprobe@{{csiLivenessProbeImageDigest}} sig-storage/livenessprobe:{{csiLivenessProbeImageTag}}
mirror registry.k8s.io/sig-storage/csi-provisioner@{{csiProvisionerImageDigest}} sig-storage/csi-provisioner:{{csiProvisionerImageTag}}

# ScyllaDB Manager
mirror docker.io/scylladb/scylla-manager@{{scyllaDBManagerImageDigest}} scylladb/scylla-manager:{{scyllaDBManagerVersion}}

# Monitoring
mirror quay.io/prometheus-operator/prometheus-operator:v{{prometheusOperatorVersion}} prometheus-operator/prometheus-operator:v{{prometheusOperatorVersion}}
mirror quay.io/prometheus-operator/prometheus-config-reloader:v{{prometheusOperatorVersion}} prometheus-operator/prometheus-config-reloader:v{{prometheusOperatorVersion}}
mirror quay.io/prometheus/prometheus:v{{prometheusVersion}} prometheus/prometheus:v{{prometheusVersion}}
mirror docker.io/grafana/grafana:{{grafanaVersion}} grafana/grafana:{{grafanaVersion}}
mirror registry.access.redhat.com/ubi9/ubi@{{bashToolsImageDigest}} ubi9/ubi:{{bashToolsImageTag}}
:::

The commands:

- **Keep the repository path and the tag of each image.**
  ScyllaDB Operator reads the ScyllaDB version from the tag of the ScyllaDB image, and the Helm charts add the image names `scylla-operator` and `scylla-manager` to the repository you set.
- **Copy all platforms and keep the digests**, with `--all` and `--preserve-digests`.
  Most default image references are pinned by digest, and a copy of only one platform gets a different digest.
- **Copy by digest when the default reference has one**, because a tag can move after a release.
  skopeo doesn't accept a source with both a tag and a digest, so these sources leave the tag out.
- **Leave out the signatures**, with `--remove-signatures`.
  Where skopeo is set up to read the signatures of Red Hat images, it can't write them to another registry, and the copy fails.

{doc}`Container images </reference/container-images>` describes which Pods use each image.
