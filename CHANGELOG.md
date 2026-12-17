# Table of Contents

- [1.22.1](#1221)
- [1.23.0](#1230)
- [1.22.0](#1220)
- [1.21.1](#1211)
- [1.20.3](#1203)
- [1.21.0](#1210)
- [1.20.2](#1202)
- [1.20.1](#1201)
- [1.19.2](#1192)
- [Before 2026-03-11](#versions-released-before-2026-03-11)

## Unreleased

### Features & Enhancements

- The operator creates the node tuning namespace when it starts and recreates it if it's deleted. A namespace it creates
  has the `pod-security.kubernetes.io/enforce: privileged` label. The operator doesn't change an existing namespace.
  [#3866](https://github.com/scylladb/scylla-operator/pull/3866)
- The node tuning namespace is configurable with the operator's new `--node-tuning-namespace` flag, the
  `SCYLLA_OPERATOR_NODE_TUNING_NAMESPACE` environment variable, or the `nodeTuningNamespace` value of the
  `scylla-operator` Helm chart. It defaults to `scylla-operator-node-tuning`.
  [#3888](https://github.com/scylladb/scylla-operator/pull/3888)
- `ScyllaDBMonitoring` has a new `spec.imagePullSecrets` field. The secrets are used by Grafana and by the managed
  Prometheus, so they can pull their images from a registry that requires credentials.
  [#3870](https://github.com/scylladb/scylla-operator/pull/3870)
- Added `spec.nodeTuningImagePullSecrets` to `ScyllaOperatorConfig`. The node setup DaemonSet and the tuning Jobs pull
  their images with the Secrets it lists, which have to be in the node tuning namespace.
  [#3873](https://github.com/scylladb/scylla-operator/pull/3873)
- The `scylla-operator` Helm chart's `imagePullSecrets` value, which sets pull secrets for the operator and webhook
  server Pods, is now documented in `values.yaml` and the schema. The `scylla-manager` chart has a new
  `imagePullSecrets` value for the ScyllaDB Manager Deployment.
  [#3878](https://github.com/scylladb/scylla-operator/pull/3878)
- The `sidecar-injection` init container of ScyllaDB Pods now requests and is limited to `100m` CPU instead of `10m`,
  which makes ScyllaDB Pods start up to about 20 seconds faster.
  [#3876](https://github.com/scylladb/scylla-operator/pull/3876)
- ScyllaDB Operator can be installed into a namespace other than `scylla-operator`. The `scylla-operator` Helm chart
  installs it into the release namespace, or into the namespace its new `namespaceOverride` value names, so upgrading
  a release recorded in another namespace moves the operator there unless `namespaceOverride` is `scylla-operator`.
  The `scylla-manager` chart has a new `scyllaOperatorNamespace` value for its NetworkPolicy.
  [#3885](https://github.com/scylladb/scylla-operator/pull/3885)
- ScyllaDB Manager can be installed into a namespace other than `scylla-manager`. The operator registers clusters with
  ScyllaDB Manager in the namespace set with its new `--global-scylladb-manager-namespace` flag, the
  `SCYLLA_OPERATOR_GLOBAL_SCYLLADB_MANAGER_NAMESPACE` environment variable, or the `scyllaDBManagerNamespace` value of
  the `scylla-operator` Helm chart. The `scylla-manager` chart installs ScyllaDB Manager into the release namespace.
  [#3904](https://github.com/scylladb/scylla-operator/pull/3904)
- `must-gather` has a new `--additional-namespace` flag. Use it to collect the namespaces of ScyllaDB Operator,
  ScyllaDB Manager and node tuning when they aren't the default ones.
  [#3907](https://github.com/scylladb/scylla-operator/pull/3907)

### Bug fixes

- `ScyllaDBDatacenter` now mounts the ScyllaDB Manager Agent config Secret referenced in
  `scyllaDBManagerAgent.customConfigSecretRef` of a rack or of `rackTemplate` when `rackTemplate` is set. Previously
  the agents silently ran with the default config. `ScyllaCluster` wasn't affected.
  [#3828](https://github.com/scylladb/scylla-operator/pull/3828)
- Cleanup Jobs now use the image pull secrets of their `ScyllaDBDatacenter` (`spec.imagePullSecrets` of a
  `ScyllaCluster`). Existing cleanup Jobs are recreated with the pull secrets after the upgrade.
  [#3865](https://github.com/scylladb/scylla-operator/pull/3865)
- Deleting a namespace with a `ScyllaCluster` no longer hangs after ScyllaDB Manager is removed and its namespace is
  kept. The operator registers clusters with ScyllaDB Manager only while the `scylla-manager` Service exists.
  [#3881](https://github.com/scylladb/scylla-operator/pull/3881)
- The `scylladb-node-exporter` container of ScyllaDB Pods (ScyllaDB 2026.3 or later) now requests and is limited to
  `100m` CPU instead of `10m`. With `10m` it could fail to serve metrics in time and be repeatedly OOM-killed.
  Before upgrading, ensure Kubernetes nodes have `90m` of unrequested CPU for each of these Pods.
  [#3921](https://github.com/scylladb/scylla-operator/pull/3921)
- Grafana of a `ScyllaDBMonitoring` no longer downloads plugins from grafana.com when it starts. With the Grafana
  version that 1.23.0 moved to, they exceeded the size limit of the Pod's data volume, so the Pod was repeatedly
  evicted.
  [#3879](https://github.com/scylladb/scylla-operator/pull/3879)

### Dependencies

- Updated default ScyllaDB version (including `scyllaDBUtilsImage`) to `2026.4.2`.
  [#3879](https://github.com/scylladb/scylla-operator/pull/3879), [#3914](https://github.com/scylladb/scylla-operator/pull/3914)
- Updated the embedded ScyllaDB Monitoring from `4.16.1` to `4.17.2`, adding the 2026.4 dashboards and moving the
  bundled Grafana to `13.3.2` and Prometheus to `v3.16.0`.
  [#3879](https://github.com/scylladb/scylla-operator/pull/3879)
- Updated base image from `quay.io/scylladb/scylla-operator-images:base-ubi-9.8-minimal` to `quay.io/scylladb/scylla-operator-images:base-ubi-9.9-minimal`.
  [#3911](https://github.com/scylladb/scylla-operator/pull/3911)
- Updated `bashToolsImage`, which unpacks the Grafana dashboards of `ScyllaDBMonitoring`, from UBI `9.5` to `9.9`.
  [#3910](https://github.com/scylladb/scylla-operator/pull/3910)

## [1.22.1](https://github.com/scylladb/scylla-operator/releases/tag/v1.22.1)

Release date: 2026-11-03

### Highlights

- 🔒 Rebuilt the 1.22 images with updated Go dependencies on top of the current builder and base images, picking up
  the security fixes released since 1.22.0. The release brings no changes to the Operator's behavior.
- ⬆️ Updated the Kubernetes client libraries from `v0.36.4` to `v0.37.2` (Kubernetes 1.37).

### Other changes

- The core dump setup manifests now support OpenShift in addition to GKE, and the
  [core dump collection guide](https://operator.docs.scylladb.com/v1.22/troubleshoot/configure-coredumps.html) covers
  it. The manifests moved from `examples/gke/coredumps` to `examples/common/coredumps`, so links to the old path no
  longer resolve on the `v1.22` branch.
  [#3759](https://github.com/scylladb/scylla-operator/pull/3759)

### Dependencies

- Rebuilt the images on the current `quay.io/scylladb/scylla-operator-images:golang-1.27` builder image and
  `quay.io/scylladb/scylla-operator-images:base-ubi-9.8-minimal` base image. The tags are the same as in 1.22.0, but
  the images behind them have been updated since.
- Updated `k8s.io/*` modules from `v0.36.4` to `v0.37.2`, moving the Kubernetes client libraries the Operator uses to
  talk to the Kubernetes API from Kubernetes 1.36 to 1.37. The CRDs are regenerated from the new types, so the Pod
  fields added in Kubernetes 1.37 are now accepted where the Operator's APIs embed Kubernetes ones. Apply the updated
  CRDs when upgrading.
  [#3823](https://github.com/scylladb/scylla-operator/pull/3823)
- Updated `sigs.k8s.io/controller-runtime` from `v0.24.1` to `v0.25.2`.
  [#3823](https://github.com/scylladb/scylla-operator/pull/3823)
- Updated `github.com/prometheus-operator/prometheus-operator/pkg/client` from `v0.86.2` and
  `github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring` from `v0.93.0` to `v0.94.2`, realigning the
  two modules on a single Prometheus Operator version. These define and access the `Prometheus` and `ServiceMonitor`
  resources that the `ScyllaDBMonitoring` controller manages.
  [#3823](https://github.com/scylladb/scylla-operator/pull/3823)
- Updated the ScyllaDB Manager client modules (`github.com/scylladb/scylla-manager/v3/*`), used to communicate with
  ScyllaDB Manager, to their `2026-10-30` revision.
  [#3823](https://github.com/scylladb/scylla-operator/pull/3823)

<details><summary>Other dependencies updates</summary>

- `github.com/prometheus/client_golang` from `v1.24.1` to `v1.25.0`.
- `github.com/grafana/grafana-openapi-client-go` to its `2026-10-15` revision.
- `github.com/aws/aws-sdk-go-v2` from `v1.43.7` to `v1.47.5`, along with the rest of the AWS SDK modules and
  `github.com/aws/smithy-go` from `v1.27.9` to `v1.28.7`.
- `cloud.google.com/go/compute/metadata` from `v0.9.0` to `v0.10.0`.
- `google.golang.org/grpc` from `v1.83.1` to `v1.85.0`.
- `golang.org/x/*` modules, e.g. `golang.org/x/sys` from `v0.47.0` to `v0.49.0` and `golang.org/x/net` from `v0.58.0` to `v0.62.0`.
- `github.com/go-openapi/*` modules, e.g. `runtime` from `v0.33.1` to `v0.33.4` and `strfmt` from `v0.27.0` to `v0.27.4`.
- `github.com/godbus/dbus/v5` from `v5.2.2` to `v5.2.4`.
- `github.com/onsi/ginkgo/v2` from `v2.32.1` to `v2.33.1` and `github.com/onsi/gomega` from `v1.42.1` to `v1.44.0`.
- `github.com/magiconair/properties` from `v1.18.11` to `v1.18.12`.

All of them landed in [#3823](https://github.com/scylladb/scylla-operator/pull/3823).

</details>

## [1.23.0](https://github.com/scylladb/scylla-operator/releases/tag/v1.23.0)

Release date: 2026-10-26

### Highlights

- 🚀 Nodes can now be decommissioned in parallel. With `enableParallelNodeOperations` enabled, all the nodes a rack is
  scaled down by leave the cluster at once, and the new `status.racks[].decommissioningNodes` and
  `status.racks[].decommissioningMembers` fields list them.
- 🔐 The operator now issues ECDSA P-384 certificates by default. Existing RSA certificates are reissued after the
  upgrade unless `--crypto-key-type=RSA` is set.
- 🧹 The experimental `ScyllaDBCluster` and `RemoteKubernetesCluster` CRDs are no longer supported. Existing objects
  have to be deleted before upgrading. Multi-datacenter clusters are set up as described in the
  [multi-datacenter deployment guide](https://operator.docs.scylladb.com/stable/deploy-scylladb/deploy-multi-datacenter-cluster.html).
- 🛡️ Decreasing the CPU limit of ScyllaDB containers and removing a rack that still has nodes leaving the cluster are
  now rejected on admission, as both leave the cluster in a state that is recoverable only with human intervention.
- ⬆️ Added support for ScyllaDB `2026.3.4` and ScyllaDB Manager `3.13.0`, which are now the default versions.

### Upgrade requirements

**This release requires manual actions before the upgrade. Skipping them can lead to data loss.**
Follow the [1.22 to 1.23 upgrade guide](https://operator.docs.scylladb.com/v1.23/upgrade/upgrade-operator.html#122-to-123)
before upgrading.

### Removals

- Experimental CRDs `ScyllaDBCluster` (not to be confused with `ScyllaCluster`) and `RemoteKubernetesCluster` together
  with the internal `RemoteOwner` API are no longer supported. Existing objects and CRDs are not removed by the upgrade; delete the objects before upgrading and
  the CRDs afterwards, as described in the upgrade guide. The supported way to deploy multi-datacenter setups is described in the [guide](https://operator.docs.scylladb.com/stable/deploy-scylladb/deploy-multi-datacenter-cluster.html).
  [#3671](https://github.com/scylladb/scylla-operator/pull/3671)
- `ScyllaDBCluster` (not to be confused with `ScyllaCluster`) is no longer a supported value of `spec.scyllaDBClusterRef.kind` in `ScyllaDBManagerTask` and
  `ScyllaDBManagerClusterRegistration`. `ScyllaDBDatacenter` remains the only supported kind.
  [#3671](https://github.com/scylladb/scylla-operator/pull/3671)

### Features & Enhancements

- The `enableParallelNodeOperations` field of `ScyllaCluster.spec` and `ScyllaDBDatacenter.spec` now also controls how
  nodes are decommissioned. With it enabled, all the nodes a rack is scaled down by are decommissioned at once and the
  StatefulSet is scaled below them as they finish, and a decommission in one rack no longer holds the scaling of the other
  racks. With it disabled, nodes are still decommissioned one at a time across the datacenter. Note that objects
  created with an earlier release with the field set to `true`, e.g. by the defaulting on creation, decommission nodes
  in parallel after the upgrade without any change to the spec.
  [#3639](https://github.com/scylladb/scylla-operator/pull/3639)
- Added `status.racks[].decommissioningNodes` to `ScyllaDBDatacenter` and `status.racks[].decommissioningMembers` to
  `ScyllaCluster`, listing the nodes that are leaving the cluster.
  [#3623](https://github.com/scylladb/scylla-operator/pull/3623)
- The operator now issues ECDSA P-384 certificates by default instead of RSA ones. After the upgrade, existing
  certificates are reissued with ECDSA keys, unless `--crypto-key-type=RSA` is set.
  [#3719](https://github.com/scylladb/scylla-operator/pull/3719)
- Decreasing the CPU limit of the ScyllaDB container of a `ScyllaCluster` or `ScyllaDBDatacenter` rack is now rejected
  on admission, unless the object is annotated with `scylla-operator.scylladb.com/force-scylladb-cpu-decrease: "true"`.
  To lower it, replace the nodes one by one as described in the
  [guide](https://operator.docs.scylladb.com/stable/operate/resize-nodes-in-a-rack.html#decrease-the-cpu).
  [#3753](https://github.com/scylladb/scylla-operator/pull/3753)
- Raising the number of nodes of a `ScyllaDBDatacenter` rack, or of members of a `ScyllaCluster` rack, above its nodes
  leaving the cluster now produces an admission warning. The change is accepted, but it isn't applied until the leaving
  nodes have finished decommissioning and been removed.
  [#3633](https://github.com/scylladb/scylla-operator/pull/3633)

### Bug Fixes

- Fixed a rack getting stuck forever when its node count was changed while one of its nodes was being decommissioned.
  A node whose decommission has started must now finish leaving, together with its Service and PVC, before the rack
  applies a raised node count, while a lowered one extends the scale-down right away. The deferred change is reported with the `DeferringRackNodeCountChange`
  reason in the `Progressing` condition. Capacity that comes back is bootstrapped as new, empty nodes.
  [#3629](https://github.com/scylladb/scylla-operator/pull/3629)
- Fixed a `ScyllaDBDatacenter` or `ScyllaCluster` rack being scaled up over a node that was leaving the cluster when
  its node count was raised right after being lowered.
  [#3681](https://github.com/scylladb/scylla-operator/pull/3681), [#3686](https://github.com/scylladb/scylla-operator/pull/3686)
- Fixed nodes being decommissioned dropping out of `ScyllaDBDatacenterNodesStatusReport`, which blocked bootstrapping
  new nodes for the duration of the decommission.
  [#3615](https://github.com/scylladb/scylla-operator/pull/3615)
- Fixed decommissioning a node which hasn't finished bootstrapping failing with an unexpected operation mode error
  instead of waiting for the node to reach the normal mode.
  [#3615](https://github.com/scylladb/scylla-operator/pull/3615)
- Removing a rack of a `ScyllaDBDatacenter` or a `ScyllaCluster` that still has nodes leaving the cluster is now
  rejected on admission.
  [#3633](https://github.com/scylladb/scylla-operator/pull/3633)
- Fixed the `ScyllaDBDatacenter` controller updating the status in a loop while any member Service was missing its
  hostID annotation, e.g. during bootstrap.
  [#3626](https://github.com/scylladb/scylla-operator/pull/3626)
- The ScyllaDB Manager Agent container's readiness is now probed with an HTTPS `GET /ping` against the agent API
  instead of a TCP socket check. The TCP probe closed each connection without a TLS handshake, making the agent log
  `http: TLS handshake error from <kubelet>: EOF` every 10 seconds on every node.
  [#3673](https://github.com/scylladb/scylla-operator/pull/3673)
- Fixed `ScyllaDBDatacenter` or `ScyllaCluster` `.status` briefly reporting a rack as rolled out for a spec change
  whose rollout had not started yet.
  [#3681](https://github.com/scylladb/scylla-operator/pull/3681), [#3691](https://github.com/scylladb/scylla-operator/pull/3691)
- Annotations removed from a `ScyllaCluster` are now removed from its `ScyllaDBDatacenter` as well.
  [#3753](https://github.com/scylladb/scylla-operator/pull/3753)

### Other changes

- The [core dump collection guide](https://operator.docs.scylladb.com/stable/troubleshoot/configure-coredumps.html) now
  covers OKE and OpenShift.
  [#3750](https://github.com/scylladb/scylla-operator/pull/3750), [#3768](https://github.com/scylladb/scylla-operator/pull/3768)

### Dependencies

- Updated default ScyllaDB version (including `scyllaDBUtilsImage`) from `2026.2.5` to `2026.3.4`.
  [#3558](https://github.com/scylladb/scylla-operator/pull/3558), [#3701](https://github.com/scylladb/scylla-operator/pull/3701), [#3716](https://github.com/scylladb/scylla-operator/pull/3716), [#3775](https://github.com/scylladb/scylla-operator/pull/3775)
- Updated default ScyllaDB Manager version from `3.12.0` to `3.13.0`.
  [#3662](https://github.com/scylladb/scylla-operator/pull/3662), [#3776](https://github.com/scylladb/scylla-operator/pull/3776)
- Updated the embedded ScyllaDB Monitoring from `4.15.2` to `4.16.1`, moving the bundled Grafana to `13.2.2` and
  Prometheus to `v3.14.0`. The Grafana Deployment now starts the container with `grafana server` instead of the
  `grafana-server` wrapper, which is no longer shipped in Grafana 13 images.
  [#3558](https://github.com/scylladb/scylla-operator/pull/3558), [#3695](https://github.com/scylladb/scylla-operator/pull/3695)
- Updated Prometheus Operator from `0.93.1` to `0.94.1`.
  [#3558](https://github.com/scylladb/scylla-operator/pull/3558), [#3694](https://github.com/scylladb/scylla-operator/pull/3694)
- Updated `k8s.io/*` modules from `v0.36.4` to `v0.37.0`, moving the Kubernetes client libraries the Operator uses to talk
  to the Kubernetes API from Kubernetes 1.36 to 1.37.
  [#3653](https://github.com/scylladb/scylla-operator/pull/3653)
- `sigs.k8s.io/controller-runtime` from `v0.24.1` to `v0.25.2` and `controller-gen` from `v0.21.0` to `v0.23.0`.
  [#3653](https://github.com/scylladb/scylla-operator/pull/3653), [#3709](https://github.com/scylladb/scylla-operator/pull/3709)
- Updated cert-manager in the third-party example manifests from `v1.21.1` to `v1.21.2`.
  [#3661](https://github.com/scylladb/scylla-operator/pull/3661)

## [1.22.0](https://github.com/scylladb/scylla-operator/releases/tag/v1.22.0)

Release date: 2026-09-02

### Highlights

- 🚀 ScyllaDB nodes can now bootstrap in parallel, which significantly cuts the time to bring up a cluster. Newly
  created clusters have it enabled by default; existing clusters can opt in with the new
  `enableParallelNodeOperations` field (requires ScyllaDB 2026.2 or later).
- 🧩 Added support for running ScyllaDB 2026.3, which no longer bundles node-exporter: the operator now runs
  `scylladb-node-exporter` as a dedicated sidecar container for these versions.
- ⚙️ The webhook server now applies API defaults to `ScyllaClusters` and `ScyllaDBDatacenters` on creation via a new
  mutating admission webhook.
- 🛠️ `NodeConfig` can now pass extra flags to `mkfs` when creating filesystems on local disks.
- 🐛 Fixed nodes being skipped by cleanup after the token ring changed.
- 🐛 Fixed the operator generating duplicate CAs after cache misses, which accumulated in the served CA bundles.
- ⬆️ Updated default ScyllaDB version to `2026.2.5` and ScyllaDB Manager to `3.12.0`.

### Features & Enhancements

- ScyllaDB nodes can now bootstrap in parallel. With `enableParallelNodeOperations: true`, the nodes of a rack are
  started without each one waiting for the previous ordinal to become ready, and all missing racks are created in a
  single sync rather than one per requeue, which cuts the time to bring up a cluster. Creating them still waits for any
  in-flight scaling, update or upgrade of the existing racks to settle. Newly created clusters have it enabled by
  default, while existing ones keep bootstrapping sequentially and can opt in. It can be changed on a running cluster
  without disruptions to existing nodes. Parallel bootstrap isn't available for datacenters managed by
  `ScyllaDBCluster`, which always bootstraps sequentially.
  [#3578](https://github.com/scylladb/scylla-operator/pull/3578), [#3588](https://github.com/scylladb/scylla-operator/pull/3588)
- Added an optional `enableParallelNodeOperations` boolean field to `ScyllaCluster.spec` and
  `ScyllaDBDatacenter.spec`. Enabling it requires ScyllaDB 2026.2 or later, declared with a semver-parseable image tag.
  In this release it only controls how nodes are started. Its scope is expected to widen in a future release, where it
  will also allow decommissioning nodes in parallel, so setting it to `true` now takes effect for those operations after
  an upgrade, without another change to the spec.
  [#3568](https://github.com/scylladb/scylla-operator/pull/3568)
- The webhook server now serves a mutating admission webhook that applies API defaults to `ScyllaClusters` and
  `ScyllaDBDatacenters` on creation. Matching `MutatingWebhookConfiguration` is added to the operator's manifests.
  [#3579](https://github.com/scylladb/scylla-operator/pull/3579)
- Added an optional `flags` field to `NodeConfig` `spec.localDiskSetup.filesystems[]`, passing extra options to `mkfs`
  when the filesystem is created. Only newly created filesystems are affected — existing filesystems are not
  reformatted. The bundled example `NodeConfigs` now disable the XFS `rmapbt` and `reflink` features on ScyllaDB data
  volumes, following ScyllaDB recommendations. See
  [the node configuration guide](https://operator.docs.scylladb.com/stable/deploy-scylladb/before-you-deploy/configure-nodes.html)
  for details.
  [#3515](https://github.com/scylladb/scylla-operator/pull/3515)
- The ScyllaDB Manager Agent container now waits for the ScyllaDB API to become available before starting the agent,
  instead of repeatedly failing and restarting until ScyllaDB finishes its first-boot I/O tuning. Note that the changed
  container command causes a rolling restart of ScyllaDB pods when the operator is upgraded.
  [#3484](https://github.com/scylladb/scylla-operator/pull/3484)

### Bug Fixes

- Fixed nodes being skipped by cleanup after the token ring changed. The operator seeded a node's last cleaned up token
  ring hash with whatever ring state its sidecar sampled first, which exempted that node from cleanup of the ring it
  first observed. Which nodes ended up exempt depended on the race between node joins and the time for sidecar to propagate the token ring hash.
  Every node is now cleaned up once the ring changes. Note that this increases the number of cleanup jobs created at once,
  from N-1 to N for an N node cluster.
  [#3574](https://github.com/scylladb/scylla-operator/pull/3574)
- Fixed the operator generating a new CA when its caches were not yet synced, e.g. shortly after startup. The
  extraneous CAs were valid and accumulated in the served CA bundles of `ScyllaDBDatacenter`, `ScyllaCluster` and
  `ScyllaDBMonitoring` certificates. On a cache miss, the operator now verifies with a live API call that the CA
  Secret, CA bundle ConfigMap, or certificate Secret really doesn't exist before generating a new one.
  [#3467](https://github.com/scylladb/scylla-operator/pull/3467)
- Fixed the `NetworkPolicy` deployed with ScyllaDB Manager blocking the operator's access to ScyllaDB Manager's backing
  ScyllaDB cluster, which prevented the operator from managing it, e.g. stalling its version upgrades. The policy now
  also allows ingress from the `scylla-operator` namespace and was renamed from `scylla-manager-to-scylla-pod` to
  `scylla-manager-and-scylla-operator-to-scylla-pod`. When upgrading with `kubectl apply`, the object with the old name
  is left behind and can be safely deleted.
  [#3559](https://github.com/scylladb/scylla-operator/pull/3559)
- Fixed `ScyllaDBDatacenter` rollouts getting stuck when a new rack was inserted before existing racks while an existing 
  rack was still progressing. The controller now waits for all existing `StatefulSets` to roll out before a new
  `StatefulSet` is created.
  [#3513](https://github.com/scylladb/scylla-operator/pull/3513)
- Fixed the sidecar returning spurious errors during node decommission. `IsDecommissioning()` in the ScyllaDB API
  wrapper incorrectly compared against `OperationalModeDecommissioned` instead of `OperationalModeDecommissioning`,
  which resulted in an unhandled error being logged.
  [#3538](https://github.com/scylladb/scylla-operator/pull/3538)
- Fixed the `ScyllaDBDatacenter` controller discarding failures to sync `ScyllaDBDatacenterNodesStatusReport` objects.
  The error was dropped instead of being aggregated into the error returned by the reconciliation, so a failed sync was
  reported as successful and the key was forgotten rather than requeued, losing the retry with backoff. The degraded
  condition was reported correctly, so this was not visible in the resource status.
  [#3587](https://github.com/scylladb/scylla-operator/pull/3587)
- Fixed `scylla-operator webhook-server --help` printing a memory address instead of the default port number.
  [#3526](https://github.com/scylladb/scylla-operator/pull/3526)

### Other changes

- Added a guide for decommissioning a datacenter of a manual multi-datacenter ScyllaDB cluster, available under
  Operate. It covers stopping client traffic, repairing, removing the datacenter from keyspace replication (for both
  tablets and vnodes keyspaces), scaling the datacenter's racks to zero for a clean Operator-driven decommission,
  removing stale external seeds, and cleaning up the ScyllaCluster.
  [#3636](https://github.com/scylladb/scylla-operator/pull/3636)
- ScyllaDB Operator now runs `scylladb-node-exporter` as a dedicated sidecar container for ScyllaDB clusters running
  version 2026.3 or later, since these versions no longer bundle node-exporter. The node-exporter container image is configurable via
  `ScyllaOperatorConfig.spec.scyllaDBNodeExporterImage`.
  [#3482](https://github.com/scylladb/scylla-operator/pull/3482)
- The bootstrap barrier now only takes into account nodes that have already joined the ScyllaDB cluster and own tokens
  in it. `ScyllaDBDatacenterNodesStatusReport` reflects the same: a node appears in it only once it's a member of the
  ScyllaDB cluster, so the absence of an entry no longer implies the corresponding node is missing or unhealthy.
  Previously every node expected to exist in the Kubernetes state was required to be reported and UP, including nodes
  that hadn't joined yet and couldn't report their status.
  [#3530](https://github.com/scylladb/scylla-operator/pull/3530)
- Restored the multi-datacenter documentation, which was dropped by the docs restructuring in 1.21. The guide for
  deploying a multi-datacenter ScyllaDB cluster, and the guides for preparing interconnected EKS and GKE clusters to
  run it on, are available again under Deploy ScyllaDB and Provision infrastructure respectively.
  [#3564](https://github.com/scylladb/scylla-operator/pull/3564)
- Corrected the API reference for `ScyllaCluster.spec.datacenter.racks[].scyllaAgentConfig`. Its description
  previously referred to a ConfigMap, but the operator has always resolved this field to a Secret, since the
  Scylla Manager Agent config may contain a sensitive auth token. Only the field description and generated
  reference were updated — the expected resource type and runtime behavior are unchanged.
  [#3534](https://github.com/scylladb/scylla-operator/pull/3534)

### Dependencies

- Updated default ScyllaDB version from `2026.1.3` to `2026.2.5`, along with `scyllaDBUtilsImage` from
  `docker.io/scylladb/scylla:2026.1.0` to `docker.io/scylladb/scylla:2026.2.5`. The default Grafana platform dashboard
  now targets ScyllaDB 2026.2.
  [#3456](https://github.com/scylladb/scylla-operator/pull/3456), [#3604](https://github.com/scylladb/scylla-operator/pull/3604), [#3617](https://github.com/scylladb/scylla-operator/pull/3617)
- Updated default ScyllaDB Manager version from `3.10.1` to `3.12.0`.
  [#3461](https://github.com/scylladb/scylla-operator/pull/3461), [#3471](https://github.com/scylladb/scylla-operator/pull/3471), [#3487](https://github.com/scylladb/scylla-operator/pull/3487), [#3520](https://github.com/scylladb/scylla-operator/pull/3520)
- Updated the embedded ScyllaDB Monitoring from `4.14.3` to `4.15.2`, moving the bundled Grafana to `12.4.6` and
  Prometheus to `v3.12.0`.
  [#3448](https://github.com/scylladb/scylla-operator/pull/3448), [#3485](https://github.com/scylladb/scylla-operator/pull/3485), [#3536](https://github.com/scylladb/scylla-operator/pull/3536)
- Updated `local-csi-driver` in the example manifests from `0.5.0` to `1.0.1`. The manifests are now generated from a
  single configured version.
  [#3542](https://github.com/scylladb/scylla-operator/pull/3542), [#3556](https://github.com/scylladb/scylla-operator/pull/3556), [#3557](https://github.com/scylladb/scylla-operator/pull/3557)
- Updated cert-manager in the third-party example manifests from `v1.20.2` to `v1.21.1`.
  [#3480](https://github.com/scylladb/scylla-operator/pull/3480), [#3493](https://github.com/scylladb/scylla-operator/pull/3493), [#3533](https://github.com/scylladb/scylla-operator/pull/3533)
- Updated Prometheus Operator, in the third-party example manifests and in the client modules defining and accessing
  the `Prometheus` and `ServiceMonitor` resources that the `ScyllaDBMonitoring` controller manages, from `v0.91.0`
  to `v0.93.1`.
  [#3477](https://github.com/scylladb/scylla-operator/pull/3477), [#3528](https://github.com/scylladb/scylla-operator/pull/3528), [#3580](https://github.com/scylladb/scylla-operator/pull/3580)
- Bumped builder image from `quay.io/scylladb/scylla-operator-images:golang-1.26` to `quay.io/scylladb/scylla-operator-images:golang-1.27`,
  raising the `go` directive in `go.mod` to `1.27.0`. Building the Operator from source, or importing its Go modules,
  now requires a Go 1.27 toolchain.
  [#3609](https://github.com/scylladb/scylla-operator/pull/3609)
- Updated base image from `quay.io/scylladb/scylla-operator-images:base-ubi-9.7-minimal` to `quay.io/scylladb/scylla-operator-images:base-ubi-9.8-minimal`.
  [#3608](https://github.com/scylladb/scylla-operator/pull/3608)
- Updated `k8s.io/*` modules from `v0.36.1` to `v0.36.4`, picking up the latest patch fixes of the Kubernetes 1.36
  client libraries the Operator uses to talk to the Kubernetes API.
  [#3613](https://github.com/scylladb/scylla-operator/pull/3613)
- Updated the ScyllaDB Manager client modules (`github.com/scylladb/scylla-manager/v3/*`), used to communicate with
  ScyllaDB Manager, to their `2026-08-21` revision.
  [#3613](https://github.com/scylladb/scylla-operator/pull/3613)

<details><summary>Other dependencies updates</summary>

- `github.com/prometheus/client_golang` from `v1.23.2` to `v1.24.1`.
- `github.com/grafana/grafana-openapi-client-go` to its `2026-07-24` revision.
- `github.com/scylladb/gocql` (replacing `github.com/gocql/gocql`) from `v1.18.0` to `v1.19.0`.
- `github.com/aws/aws-sdk-go-v2` from `v1.41.7` to `v1.43.7`, along with the rest of the AWS SDK modules and
  `github.com/aws/smithy-go` from `v1.25.1` to `v1.27.9`.
- `google.golang.org/grpc` from `v1.81.1` to `v1.83.1`.
- `golang.org/x/*` modules, e.g. `golang.org/x/sys` from `v0.44.0` to `v0.47.0` and `golang.org/x/net` from `v0.54.0` to `v0.58.0`.
- `github.com/go-openapi/*` modules, e.g. `runtime` from `v0.31.0` to `v0.33.1` and `strfmt` from `v0.26.2` to `v0.27.0`.
- `github.com/onsi/ginkgo/v2` from `v2.29.0` to `v2.32.1` and `github.com/onsi/gomega` from `v1.41.0` to `v1.42.1`.
- `github.com/magiconair/properties` from `v1.8.10` to `v1.18.11`.

These landed through routine dependency updates:
[#3455](https://github.com/scylladb/scylla-operator/pull/3455), [#3469](https://github.com/scylladb/scylla-operator/pull/3469), [#3475](https://github.com/scylladb/scylla-operator/pull/3475), [#3479](https://github.com/scylladb/scylla-operator/pull/3479), [#3486](https://github.com/scylladb/scylla-operator/pull/3486), [#3499](https://github.com/scylladb/scylla-operator/pull/3499), [#3506](https://github.com/scylladb/scylla-operator/pull/3506), [#3517](https://github.com/scylladb/scylla-operator/pull/3517), [#3541](https://github.com/scylladb/scylla-operator/pull/3541), [#3613](https://github.com/scylladb/scylla-operator/pull/3613), [#3616](https://github.com/scylladb/scylla-operator/pull/3616)

</details>

## [1.21.1](https://github.com/scylladb/scylla-operator/releases/tag/v1.21.1)

Release date: 2026-08-11

### Highlights

- 🐛 Fixed `ScyllaDBDatacenter` rollouts getting stuck when a new rack was inserted before existing racks while an existing rack was still progressing.
- 🐛 Fixed the sidecar returning spurious errors during node decommission.

### Bug Fixes

- Fixed `ScyllaDBDatacenter` rollouts getting stuck when a new rack was inserted before existing racks while an existing
  rack was still progressing. The controller now waits for all existing `StatefulSets` to roll out before a new
  `StatefulSet` is created.
  [#3549](https://github.com/scylladb/scylla-operator/pull/3549)
- Fixed the sidecar returning spurious errors during node decommission. `IsDecommissioning()` in the ScyllaDB API
  wrapper incorrectly compared against `OperationalModeDecommissioned` instead of `OperationalModeDecommissioning`,
  which resulted in an unhandled error being logged.
  [#3548](https://github.com/scylladb/scylla-operator/pull/3548)

### Dependencies

- Updated `k8s.io/*` modules from `v0.36.1` to `v0.36.3`, picking up the latest patch fixes of the Kubernetes 1.36 client
  libraries the Operator uses to talk to the Kubernetes API.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551)
- Updated `github.com/prometheus-operator/prometheus-operator/pkg/client` from `v0.86.2` to `v0.93.0` and
  `github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring` from `v0.91.0` to `v0.93.0`, realigning the two
  modules on a single Prometheus Operator version. These define and access the `Prometheus` and `ServiceMonitor` resources
  that the `ScyllaDBMonitoring` controller manages.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- Updated the ScyllaDB Manager client modules (`github.com/scylladb/scylla-manager/v3/*`), used to communicate with
  ScyllaDB Manager, to their `2026-08-06` revision.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551), [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- Updated `github.com/prometheus/client_golang` from `v1.23.2` to `v1.24.1`, the library exposing the Operator's own metrics.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- Updated `github.com/grafana/grafana-openapi-client-go`, used by the `ScyllaDBMonitoring` controller to configure Grafana,
  to its `2026-07-24` revision.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)

<details><summary>Other dependencies updates</summary>

- `github.com/aws/aws-sdk-go-v2` from `v1.41.7` to `v1.43.4`, along with the rest of the AWS SDK modules and
  `github.com/aws/smithy-go` from `v1.25.1` to `v1.27.6`.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551), [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- `google.golang.org/grpc` from `v1.81.1` to `v1.83.0`.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- `golang.org/x/sys` from `v0.44.0` to `v0.47.0`.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551)
- `github.com/go-openapi/runtime` from `v0.31.0` to `v0.33.0` and `github.com/go-openapi/strfmt` from `v0.26.2` to `v0.27.0`.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551), [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- `github.com/magiconair/properties` from `v1.8.10` to `v1.18.11`.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- `github.com/onsi/ginkgo/v2` from `v2.29.0` to `v2.32.0` and `github.com/onsi/gomega` from `v1.41.0` to `v1.42.1`.
  [#3566](https://github.com/scylladb/scylla-operator/pull/3566)
- `go` directive in `go.mod` from `1.26.0` to `1.26.3`.
  [#3551](https://github.com/scylladb/scylla-operator/pull/3551)

</details>

## [1.20.3](https://github.com/scylladb/scylla-operator/releases/tag/v1.20.3)

Release date: 2026-08-11

### Highlights

- 🐛 Fixed the sidecar returning spurious errors during node decommission.
- ⬆️ Updated the Kubernetes client libraries from `v0.35.3` to `v0.36.3` (Kubernetes 1.36).

### Bug Fixes

- Fixed the sidecar returning spurious errors during node decommission. `IsDecommissioning()` in the ScyllaDB API
  wrapper incorrectly compared against `OperationalModeDecommissioned` instead of `OperationalModeDecommissioning`,
  which resulted in an unhandled error being logged.
  [#3547](https://github.com/scylladb/scylla-operator/pull/3547)
- Fixed a garbled generation number in the error reported by the `NodeConfig` controller when a node condition is missing
  for the observed generation. The generation was formatted with `%q` instead of `%d`, rendering it as
  `%!q(int64=...)`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550)

### Dependencies

- Updated `k8s.io/*` modules from `v0.35.3` to `v0.36.3`, moving the Kubernetes client libraries the Operator uses to talk
  to the Kubernetes API from Kubernetes 1.35 to 1.36.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- Updated `github.com/prometheus-operator/prometheus-operator/pkg/client` and
  `github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring` from `v0.89.0` to `v0.93.0`. These define and
  access the `Prometheus` and `ServiceMonitor` resources that the `ScyllaDBMonitoring` controller manages.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- Updated the ScyllaDB Manager client modules (`github.com/scylladb/scylla-manager/v3/*`), used to communicate with
  ScyllaDB Manager, to their `2026-08-06` revision.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- Updated `github.com/prometheus/client_golang` from `v1.23.2` to `v1.24.1`, the library exposing the Operator's own metrics.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- Updated `github.com/grafana/grafana-openapi-client-go`, used by the `ScyllaDBMonitoring` controller to configure Grafana,
  to its `2026-07-24` revision.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- Raised the `go` directive in `go.mod` from `1.25.1` to `1.26.3`. Building the Operator from source, or importing its Go
  modules, now requires a Go 1.26 toolchain. The builder image has been on `golang-1.26` since 1.20.1.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550)

<details><summary>Other dependencies updates</summary>

- `github.com/aws/aws-sdk-go-v2` from `v1.41.4` to `v1.43.4`, along with the rest of the AWS SDK modules and
  `github.com/aws/smithy-go` from `v1.24.2` to `v1.27.6`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `google.golang.org/grpc` from `v1.79.3` to `v1.83.0`.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `golang.org/x/sys` from `v0.42.0` to `v0.47.0`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550)
- `github.com/go-git/go-git/v5` from `v5.17.0` to `v5.19.2`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `github.com/go-openapi/runtime` from `v0.29.3` to `v0.33.0` and `github.com/go-openapi/strfmt` from `v0.26.1` to `v0.27.0`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `github.com/magiconair/properties` from `v1.8.10` to `v1.18.11`.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `go.uber.org/config` from `v1.4.0` to `v1.4.1`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550)
- `github.com/onsi/ginkgo/v2` from `v2.28.1` to `v2.32.0` and `github.com/onsi/gomega` from `v1.39.1` to `v1.42.1`.
  [#3550](https://github.com/scylladb/scylla-operator/pull/3550), [#3565](https://github.com/scylladb/scylla-operator/pull/3565)
- `sigs.k8s.io/controller-runtime` from `v0.23.3` to `v0.24.1`.
  [#3565](https://github.com/scylladb/scylla-operator/pull/3565)

</details>

## [1.21.0](https://github.com/scylladb/scylla-operator/releases/tag/v1.21.0)

Release date: 2026-05-20

### Highlights

- Oracle Kubernetes Engine (OKE) is now a supported platform. Refer to the [OKE reference deployment](https://operator.docs.scylladb.com/v1.21/deploy-scylladb/reference-deployments/reference-deployment-oke.html) in documentation.
- Added ECDSA as an alternative to RSA for TLS certificate key generation.
- Prometheus Operator is now an optional dependency; setups without its CRDs are fully supported.
- ⚠️  `ScyllaCluster` backup/repair task names not conforming to RFC 1123 are now rejected (previously warned).
- 🐛 Several bug fixes including identity service selector, monitoring status conditions, and `must-gather` resilience.

### Upgrade requirements
  
Please refer to the [1.20 to 1.21 upgrade guide](https://operator.docs.scylladb.com/v1.21/upgrade/upgrade-operator.html#to-1-21).

### Deprecations

- `ScyllaCluster` backup and repair task names not conforming to RFC 1123 subdomain requirements (e.g. containing underscores `_`)
  are now rejected on object creation or update. The operator will refuse to start if any existing `ScyllaClusters` have non-conforming task names.
  [#3326](https://github.com/scylladb/scylla-operator/pull/3326)
- `ScyllaCluster` `spec.exposeOptions.cql` and `ScyllaDBDatacenter` `spec.exposeOptions.cql` are deprecated and will be removed
  in a future release, along with operator support for exposing CQL over an SNI proxy. The admission webhook emits a warning
  when these fields are set.
  [#3410](https://github.com/scylladb/scylla-operator/pull/3410)
- `ScyllaDBMonitoring` `spec.type` value `SaaS` is deprecated and will be removed in a future release. The admission webhook
  emits a warning when `SaaS` is explicitly set. The default value of `spec.type` changed from `SaaS` to `Platform`; existing
  objects that omit `spec.type` will render `Platform` dashboards after the upgrade.
  [#3410](https://github.com/scylladb/scylla-operator/pull/3410)
- `--crypto-key-size` flag is now deprecated and remains accepted as a one-to-one alias for `--crypto-rsa-key-size`. It does not affect ECDSA key size.
  Use `--crypto-rsa-key-size` to configure RSA key size and `--crypto-ecdsa-key-size` to configure ECDSA curve bit-size.
### Features & Enhancements

- Prometheus Operator is now an optional dependency. Setups without Prometheus Operator CRDs (`monitoring.coreos.com/v1`) are
  fully supported. The Operator detects these CRDs at startup and enables the `ScyllaDBMonitoring` controller only when they are present.
  If the CRDs are not found, an informational log message is printed.
  Refer to the [monitoring setup guide](https://operator.docs.scylladb.com/stable/management/monitoring/setup.html#requirements) for detailed instructions.
  [#3386](https://github.com/scylladb/scylla-operator/pull/3386)
- Added ECDSA as an alternative to RSA for TLS certificate key generation. Opt in via `--crypto-key-type=ECDSA` flag and configure curve bit-size with `--crypto-ecdsa-key-size=256|384|521` (default: 384).
  RSA key size is now configured with `--crypto-rsa-key-size` (default: 4096). The previous `--crypto-key-size` flag is deprecated and remains accepted as a one-to-one alias for `--crypto-rsa-key-size`; it does not affect the ECDSA key size.
  RSA remains the default key type.
  [#3401](https://github.com/scylladb/scylla-operator/pull/3401)

### Bug fixes

- Fixed [#2990](https://github.com/scylladb/scylla-operator/issues/2990): set monitoring scrape intervals to: 5s in
  `ServiceMonitor`, and 30s in Grafana. This overrides the global scrape interval set in Prometheus.
  [#3293](https://github.com/scylladb/scylla-operator/pull/3293)
- Fixed [#2778](https://github.com/scylladb/scylla-operator/issues/2778): `ScyllaDBDatacenter` controller now preserves
  `volumeClaimTemplates` labels and annotations from the existing `StatefulSet` instead of recomputing them, preventing
  immutable field update errors when `.spec.rackTemplate` is set on an existing `ScyllaDBDatacenter`.
  [#3309](https://github.com/scylladb/scylla-operator/pull/3309)
- Fixed [#3007](https://github.com/scylladb/scylla-operator/issues/3007): `ScyllaDBMonitoring` controller now properly 
  sets the aggregated `Available` and `Progressing` status conditions by inspecting state of the underlying Grafana `Deployment` and `Prometheus` CR.
  [#3347](https://github.com/scylladb/scylla-operator/pull/3347)
- Grafana `Deployment`'s volume name changed to the sanitized dashboard name. This prevents volume name rejections when the `ScyllaDBMonitoring` name is too long (> 19 characters).
  [#3363](https://github.com/scylladb/scylla-operator/pull/3363)
- `must-gather` resource collection now tolerates partial API discovery failures (e.g., when aggregated API servers like `metrics.k8s.io` are transiently unavailable) instead of failing entirely.
  [#3396](https://github.com/scylladb/scylla-operator/pull/3396)
- Fixed [#3302](https://github.com/scylladb/scylla-operator/issues/3302): `ScyllaCluster` `spec.version` is now a required field. Previously, an empty value was accepted but caused a silent failure in the migration controller.
  [#3385](https://github.com/scylladb/scylla-operator/pull/3385)
- Fixed [#3407](https://github.com/scylladb/scylla-operator/issues/3407): `ScyllaDBDatacenter` identity service selector now includes the `scylla-operator.scylladb.com/pod-type: scylladb-node` label, preventing cleanup job pods from being matched by the service and causing client connection failures.
  [#3409](https://github.com/scylladb/scylla-operator/pull/3409)

### Dependencies

## [1.20.2](https://github.com/scylladb/scylla-operator/releases/tag/v1.20.2)

Release date: 2026-03-25

### Highlights

- Updated default ScyllaDB version to `2026.1.0` and ScyllaDB Manager to `3.9.0`.
- 🐛 `Pod` annotation "internal.scylla.scylladb.com/scylladb-node-status-report" and `ScyllaDBDatacenterNodesStatusReport` objects now use stable ordering of entries,
  preventing random reordering and frequent updates resulting in unstable `ScyllaCluster`/`ScyllaDBDatacenter` status conditions.

### Bug Fixes

- Fixed [#3337](https://github.com/scylladb/scylla-operator/issues/3337):
  `Pod` annotation "internal.scylla.scylladb.com/scylladb-node-status-report" and `ScyllaDBDatacenterNodesStatusReport` objects now use stable ordering of entries,
  preventing random reordering and frequent updates resulting in unstable `ScyllaCluster`/`ScyllaDBDatacenter` status conditions.
  [#3359](https://github.com/scylladb/scylla-operator/pull/3359)

### Dependencies

- Updated default ScyllaDB version from `2025.4.3` to `2026.1.0` and `scyllaDBUtilsImage` from `docker.io/scylladb/scylla:2025.1.9` to `docker.io/scylladb/scylla:2026.1.0`.
  [#3344](https://github.com/scylladb/scylla-operator/pull/3344)
- Updated default ScyllaDB Manager version from `3.8.0` to `3.9.0`.
  [#3351](https://github.com/scylladb/scylla-operator/pull/3351)
- Minor go module dependencies updates.
  [#3357](https://github.com/scylladb/scylla-operator/pull/3357)

## [1.19.2](https://github.com/scylladb/scylla-operator/releases/tag/v1.19.2)

Release date: 2026-03-19

### Highlights

- 🐛 `Pod` annotation "internal.scylla.scylladb.com/scylladb-node-status-report" and `ScyllaDBDatacenterNodesStatusReport` objects now use stable ordering of entries,
  preventing random reordering and frequent updates resulting in unstable `ScyllaCluster`/`ScyllaDBDatacenter` status conditions.
- 🐛 Fixed `ScyllaCluster` status conditions not properly surfacing errors from child resources (e.g., `ScyllaDBManagerTask` apply failures)
  and misreporting observed generation after certain spec changes (e.g., `.spec.sysctls`), which could make the `Progressing`, `Degraded`, and `Available` conditions unreliable.
- ⚠️ Admission webhook now warns when `ScyllaCluster` backup or repair task names don't comply with RFC 1123 (e.g., containing underscores `_`) - **these will become errors in the next minor release (1.21)**.

### Deprecations

- `ScyllaCluster.spec.backup.tasks` and `ScyllaCluster.spec.repair.tasks` task names not compliant with RFC 1123 subdomain requirements (e.g. containing underscores `_`)
  will be rejected on object creation/update in the next minor release (1.21).

### Features & Enhancements

- Extended the admission webhook to emit warnings when `ScyllaCluster`'s backup or repair task names do not adhere to RFC 1123
  subdomain requirements (e.g. contain underscores `_`). Invalid task names currently cause silent failures where the underlying `ScyllaDBManagerTask` objects fail to be created.
  **In the next minor release (1.21), these warnings will become validation errors that prevent `ScyllaCluster` creation or updates.**
  Users must update their resources to comply with the requirements.
  [#3348](https://github.com/scylladb/scylla-operator/pull/3348)

### Bug Fixes

- Fixed [#3337](https://github.com/scylladb/scylla-operator/issues/3337):
  `Pod` annotation "internal.scylla.scylladb.com/scylladb-node-status-report" and `ScyllaDBDatacenterNodesStatusReport` objects now use stable ordering of entries,
  preventing random reordering and frequent updates resulting in unstable `ScyllaCluster`/`ScyllaDBDatacenter` status conditions.
  [#3360](https://github.com/scylladb/scylla-operator/pull/3360)
- `ScyllaCluster`'s translation controller now combines `ScyllaDBDatacenter` status conditions with its own controller partial conditions when aggregating `ScyllaCluster`'s status conditions,
  and correctly offsets their observed generations by the generation skew between the two resources.
  [#3352](https://github.com/scylladb/scylla-operator/pull/3352)

### Dependencies

- Updated base image from `quay.io/scylladb/scylla-operator-images:base-ubi-9.6-minimal` to `quay.io/scylladb/scylla-operator-images:base-ubi-9.7-minimal`.
  [#3353](https://github.com/scylladb/scylla-operator/pull/3353)
- Bumped builder image from `quay.io/scylladb/scylla-operator-images:golang-1.25` to `quay.io/scylladb/scylla-operator-images:golang-1.26`.
  [#3346](https://github.com/scylladb/scylla-operator/pull/3346)
- Updated `controller-gen` from `v0.18.0` to `v0.20.0`, along with `k8s.io/*` modules from `v0.34.3` to `v0.35.3`.
  [#3358](https://github.com/scylladb/scylla-operator/pull/3358)
- Minor go module dependencies updates. 
  [#3356](https://github.com/scylladb/scylla-operator/pull/3356)

## [1.20.1](https://github.com/scylladb/scylla-operator/releases/tag/v1.20.1)

Release date: 2026-03-11

### Highlights

- 🐛 Fixed `ScyllaCluster` status conditions not properly surfacing errors from child resources (e.g., `ScyllaDBManagerTask` apply failures) 
  and misreporting observed generation after certain spec changes (e.g., `.spec.sysctls`), which could make the `Progressing`, `Degraded`, and `Available` conditions unreliable.
- ⚠️ Admission webhook now warns when `ScyllaCluster` backup or repair task names don't comply with RFC 1123 (e.g., containing underscores `_`) - **these will become errors in the next minor release**.
- 📊 Updated ScyllaDB Monitoring to `4.14.2` with dashboard improvements and Grafana `12.3.3`.

### Deprecations

- `ScyllaCluster.spec.backup.tasks` and `ScyllaCluster.spec.repair.tasks` task names not compliant with RFC 1123 subdomain requirements (e.g. containing underscores `_`)
  will be rejected on object creation/update in the next minor release.

### Features & Enhancements 

- Extended the admission webhook to emit warnings when `ScyllaCluster`'s backup or repair task names do not adhere to RFC 1123
  subdomain requirements (e.g. contain underscores `_`). Invalid task names currently cause silent failures where the underlying `ScyllaDBManagerTask` objects fail to be created.
  **In the next minor release, these warnings will become validation errors that prevent `ScyllaCluster` creation or updates.**
  Users must update their resources to comply with the requirements.
  [#3298](https://github.com/scylladb/scylla-operator/pull/3298)

### Bug Fixes

- `ScyllaCluster`'s translation controller now combines `ScyllaDBDatacenter` status conditions with its own controller partial conditions when aggregating `ScyllaCluster`'s status conditions,
  and correctly offsets their observed generations by the generation skew between the two resources.
  [#3311](https://github.com/scylladb/scylla-operator/pull/3311) [#3321](https://github.com/scylladb/scylla-operator/pull/3321)

### Dependencies

- Updated ScyllaDB Monitoring (`github.com/scylladb/scylla-monitoring` git submodule) from `4.14.0` pre-release (`88dd086`) to `4.14.2`.
  The update includes several Grafana dashboard improvements and bug fixes, as well as a patch update to the Grafana image used (`docker.io/grafana/grafana` from `12.3.2` to `12.3.3`).
  [#3284](https://github.com/scylladb/scylla-operator/pull/3284), [#3314](https://github.com/scylladb/scylla-operator/pull/3314)
- Bumped builder image from `quay.io/scylladb/scylla-operator-images:golang-1.25` to `quay.io/scylladb/scylla-operator-images:golang-1.26`.
  [#3316](https://github.com/scylladb/scylla-operator/pull/3316)
- Minor go module dependencies updates. [#3317](https://github.com/scylladb/scylla-operator/pull/3317)

## Versions released before 2026-03-11

For versions released before 2026-03-11, the changelog information can be found in two places:
- [GitHub Releases](https://github.com/scylladb/scylla-operator/releases) for a list of pull requests grouped by category that went into a release.
- [Release Announcements in the ScyllaDB Forum](https://forum.scylladb.com/tag/operator-release/52) for an understanding-oriented summary of a release.
