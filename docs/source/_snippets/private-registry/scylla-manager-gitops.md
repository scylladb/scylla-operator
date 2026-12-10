::::::{collapse} Using private image registry: ScyllaDB Manager

Run these commands instead of applying `deploy/manager.yaml` directly.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the `scylla-manager` namespace and the image pull Secret in it, if they don't exist yet, so the Secret is there when the ScyllaDB Manager Pods start:

```shell
kubectl create namespace scylla-manager
kubectl -n=scylla-manager create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
:::

In `manager.yaml`, point the image of the ScyllaDB Manager Deployment and the images of its `ScyllaCluster` at your registry, and add the image pull Secret to both.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 5,6,9,13,14,15,16
# Deployment scylla-manager
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: scylla-manager
        image: registry.example.com/scylladb/scylla-manager:{{scyllaDBManagerVersion}}@{{scyllaDBManagerImageDigest}}
---
# ScyllaCluster scylla-manager-cluster
spec:
  repository: registry.example.com/scylladb/scylla
  agentRepository: registry.example.com/scylladb/scylla-manager-agent
  imagePullSecrets:
  - name: scylladb-registry
:::

::::

::::{group-tab} Node credentials

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/manager.yaml
:::

In `manager.yaml`, point the image of the ScyllaDB Manager Deployment and the images of its `ScyllaCluster` at your registry.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 7,11,12
# Deployment scylla-manager
spec:
  template:
    spec:
      containers:
      - name: scylla-manager
        image: registry.example.com/scylladb/scylla-manager:{{scyllaDBManagerVersion}}@{{scyllaDBManagerImageDigest}}
---
# ScyllaCluster scylla-manager-cluster
spec:
  repository: registry.example.com/scylladb/scylla
  agentRepository: registry.example.com/scylladb/scylla-manager-agent
:::

::::

::::{group-tab} OpenShift

Apply `deploy/manager.yaml` as it is: the image mirror sets redirect the pulls.
You can skip the rest of this section.

::::

:::::

Replace `registry.example.com` with your registry, and apply the manifest:

```shell
kubectl -n=scylla-manager apply --server-side -f=manager.yaml
```

::::::
