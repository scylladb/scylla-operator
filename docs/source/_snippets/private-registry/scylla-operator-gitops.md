::::::{collapse} Using private image registry: ScyllaDB Operator

Run these commands instead of applying `deploy/operator.yaml` directly.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the `scylla-operator` namespace and the image pull Secret in it, if they don't exist yet, so the Secret is there when the ScyllaDB Operator Pods start:

```shell
kubectl create namespace scylla-operator
kubectl -n=scylla-operator create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

In `operator.yaml`, point the image of both Deployments and the `SCYLLA_OPERATOR_IMAGE` environment variable at the copy in your registry, and add the image pull Secret to both Deployments.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 5,6,9,12,18,19,22
# Deployment scylla-operator
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: scylla-operator
        image: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
        env:
        - name: SCYLLA_OPERATOR_IMAGE
          value: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
---
# Deployment webhook-server
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: webhook-server
        image: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
:::

::::

::::{group-tab} Node credentials

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/deploy/operator.yaml
:::

In `operator.yaml`, point the image of both Deployments and the `SCYLLA_OPERATOR_IMAGE` environment variable at the copy in your registry.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 7,10,18
# Deployment scylla-operator
spec:
  template:
    spec:
      containers:
      - name: scylla-operator
        image: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
        env:
        - name: SCYLLA_OPERATOR_IMAGE
          value: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
---
# Deployment webhook-server
spec:
  template:
    spec:
      containers:
      - name: webhook-server
        image: registry.example.com/scylladb/scylla-operator:{{latestStableVersion}}
:::

::::

:::::

Replace `registry.example.com` with your registry.
The image is the version of ScyllaDB Operator that this documentation describes, the one the copy commands copy.

Apply the manifest:

```shell
kubectl -n=scylla-operator apply --server-side -f=operator.yaml
```

::::::
