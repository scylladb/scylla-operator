::::::{collapse} Using private image registry: images that ScyllaDB Operator deploys

Run these commands once ScyllaDB Operator is ready, after you install or upgrade it, and before you configure nodes or deploy ScyllaDB clusters.

ScyllaDB Operator takes the images for node tuning, the ScyllaDB node exporter and Grafana from the `ScyllaOperatorConfig`.
ScyllaDB Operator creates the `ScyllaOperatorConfig` with an empty `scyllaUtilsImage` and owns the field, so `--force-conflicts` lets the apply below take it over.
The apply removes the fields that an earlier `kubectl apply --server-side` set and the manifest leaves out.
If you've set other fields this way, such as `configuredClusterDomain`, add them to the manifest, and if you've set `scyllaUtilsImage` to another image, such as the workaround of the EKS reference deployment, keep yours.

:::::{tabs}

::::{group-tab} Image pull Secrets

Node tuning runs in the `scylla-operator-node-tuning` namespace, which ScyllaDB Operator creates when it starts.
If you set a custom node tuning namespace, replace `scylla-operator-node-tuning` with it in these commands.
Wait for the namespace, and create the image pull Secret there, if it doesn't exist yet:

```shell
kubectl wait --for=create --timeout=5m namespace/scylla-operator-node-tuning
kubectl -n=scylla-operator-node-tuning create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Point the images at your registry and reference the Secret in the `ScyllaOperatorConfig`:

:::{code-block} shell
:substitutions:
kubectl apply --server-side --force-conflicts -f=- <<EOF
apiVersion: scylla.scylladb.com/v1alpha1
kind: ScyllaOperatorConfig
metadata:
  name: cluster
spec:
  scyllaUtilsImage: registry.example.com/scylladb/scylla:{{scyllaDBUtilsImageTag}}@{{scyllaDBUtilsImageDigest}}
  scyllaDBNodeExporterImage: registry.example.com/scylladb/scylladb-node-exporter:{{scyllaDBNodeExporterImageTag}}@{{scyllaDBNodeExporterImageDigest}}
  unsupportedGrafanaImageOverride: registry.example.com/grafana/grafana:{{grafanaVersion}}
  unsupportedBashToolsImageOverride: registry.example.com/ubi9/ubi:{{bashToolsImageTag}}@{{bashToolsImageDigest}}
  nodeTuningImagePullSecrets:
  - name: scylladb-registry
EOF
:::

::::

::::{group-tab} Node credentials

Point the images at your registry in the `ScyllaOperatorConfig`:

:::{code-block} shell
:substitutions:
kubectl apply --server-side --force-conflicts -f=- <<EOF
apiVersion: scylla.scylladb.com/v1alpha1
kind: ScyllaOperatorConfig
metadata:
  name: cluster
spec:
  scyllaUtilsImage: registry.example.com/scylladb/scylla:{{scyllaDBUtilsImageTag}}@{{scyllaDBUtilsImageDigest}}
  scyllaDBNodeExporterImage: registry.example.com/scylladb/scylladb-node-exporter:{{scyllaDBNodeExporterImageTag}}@{{scyllaDBNodeExporterImageDigest}}
  unsupportedGrafanaImageOverride: registry.example.com/grafana/grafana:{{grafanaVersion}}
  unsupportedBashToolsImageOverride: registry.example.com/ubi9/ubi:{{bashToolsImageTag}}@{{bashToolsImageDigest}}
EOF
:::

::::

:::::

Replace `registry.example.com` with your registry.
The images are the copies of the default images of this version of ScyllaDB Operator.
When you change the `ScyllaOperatorConfig` later with `kubectl apply --server-side`, include all of these fields.

:::{note}
Pointing `unsupportedGrafanaImageOverride` and `unsupportedBashToolsImageOverride` at a copy of the default image in your registry is supported.
Using an image with a different digest than the default isn't.
:::

::::::
