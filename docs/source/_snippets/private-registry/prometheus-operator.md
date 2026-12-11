::::::{collapse} Using private image registry: Prometheus Operator

Run these commands instead of applying the Prometheus Operator manifest directly.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the `prometheus-operator` namespace and the image pull Secret in it, if they don't exist yet, so the Secret is there when the Prometheus Operator Pod starts:

```shell
kubectl create namespace prometheus-operator
kubectl -n=prometheus-operator create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/prometheus-operator.yaml
:::

In `prometheus-operator.yaml`, point the image of the Deployment at your registry and add the image pull Secret to it. Point the images that Prometheus Operator deploys at your registry too: change the `--prometheus-config-reloader` argument and add `--prometheus-default-base-image`.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 5,6,9,12,13
# Deployment prometheus-operator
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: prometheus-operator
        image: registry.example.com/prometheus-operator/prometheus-operator:v{{prometheusOperatorVersion}}
        args:
        # ...
        - --prometheus-config-reloader=registry.example.com/prometheus-operator/prometheus-config-reloader:v{{prometheusOperatorVersion}}
        - --prometheus-default-base-image=registry.example.com/prometheus/prometheus
:::

::::

::::{group-tab} Node credentials

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/prometheus-operator.yaml
:::

In `prometheus-operator.yaml`, point the image of the Deployment at your registry. Point the images that Prometheus Operator deploys at your registry too: change the `--prometheus-config-reloader` argument and add `--prometheus-default-base-image`.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 7,10,11
# Deployment prometheus-operator
spec:
  template:
    spec:
      containers:
      - name: prometheus-operator
        image: registry.example.com/prometheus-operator/prometheus-operator:v{{prometheusOperatorVersion}}
        args:
        # ...
        - --prometheus-config-reloader=registry.example.com/prometheus-operator/prometheus-config-reloader:v{{prometheusOperatorVersion}}
        - --prometheus-default-base-image=registry.example.com/prometheus/prometheus
:::

::::

:::::

The `--prometheus-config-reloader` argument applies to every `Prometheus` in the Kubernetes cluster, and `--prometheus-default-base-image` to every `Prometheus` that doesn't set its own image.
Prometheus Operator adds the version of each `Prometheus` to the base image, and you copied only the version that ScyllaDB Operator uses.
If the Kubernetes cluster has other `Prometheus` resources, make sure their Pods can pull the config reloader from your registry, and copy their Prometheus versions too or set their images.

Replace `registry.example.com` with your registry, and apply the manifest:

```shell
kubectl apply --server-side -f=prometheus-operator.yaml
```

::::::
