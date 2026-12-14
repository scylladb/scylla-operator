::::::{collapse} Using private image registry: ScyllaDB images

Do this before you create the `ScyllaCluster`.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the image pull Secret in the namespace of the `ScyllaCluster`, if it doesn't exist yet.
Like the `kubectl apply` commands on this page, this one uses the namespace of your current `kubectl` context:

```shell
kubectl create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Set these fields in the `spec` of the `ScyllaCluster`, and replace `repository` and `agentVersion` if the manifest already sets them:

:::{code-block} yaml
:substitutions:
spec:
  repository: registry.example.com/scylladb/scylla
  agentRepository: registry.example.com/scylladb/scylla-manager-agent
  agentVersion: {{agentVersion}}
  imagePullSecrets:
  - name: scylladb-registry
:::

Replace `registry.example.com` with your registry.
The ScyllaDB Pods use the same Secret for the ScyllaDB Operator and ScyllaDB node exporter images, and so do the cleanup Jobs.

::::

::::{group-tab} Node credentials

Set these fields in the `spec` of the `ScyllaCluster`, and replace `repository` and `agentVersion` if the manifest already sets them:

:::{code-block} yaml
:substitutions:
spec:
  repository: registry.example.com/scylladb/scylla
  agentRepository: registry.example.com/scylladb/scylla-manager-agent
  agentVersion: {{agentVersion}}
:::

Replace `registry.example.com` with your registry.

::::

::::{group-tab} OpenShift

Set `agentVersion` in the `spec` of the `ScyllaCluster`, and replace it if the manifest already sets it:

:::{code-block} yaml
:substitutions:
spec:
  agentVersion: {{agentVersion}}
:::

This is the version that the `ImageSetConfiguration` mirrors.
The image mirror sets redirect the pulls, so the rest of the `ScyllaCluster` stays as it is.

::::

:::::

Keep `version`: the copy commands copy the ScyllaDB version that this documentation uses.

::::::
