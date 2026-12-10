::::::{collapse} Using private image registry: cert-manager

Run these commands instead of applying the cert-manager manifest directly.

:::::{tabs}

::::{group-tab} Image pull Secrets

Create the `cert-manager` namespace and the image pull Secret in it, if they don't exist yet, so the Secret is there when the cert-manager Pods start:

```shell
kubectl create namespace cert-manager
kubectl -n=cert-manager create secret generic scylladb-registry \
  --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson=<path-to-docker-config-json>
```

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/cert-manager.yaml
:::

In `cert-manager.yaml`, point the images of the three Deployments at your registry and add the image pull Secret to them.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 5,6,9,15,16,19,25,26,29
# Deployment cert-manager-cainjector
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: cert-manager-cainjector
        image: registry.example.com/jetstack/cert-manager-cainjector:v{{certManagerVersion}}
---
# Deployment cert-manager
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: cert-manager-controller
        image: registry.example.com/jetstack/cert-manager-controller:v{{certManagerVersion}}
---
# Deployment cert-manager-webhook
spec:
  template:
    spec:
      imagePullSecrets:
      - name: scylladb-registry
      containers:
      - name: cert-manager-webhook
        image: registry.example.com/jetstack/cert-manager-webhook:v{{certManagerVersion}}
:::

::::

::::{group-tab} Node credentials

Download the manifest:

:::{code-block} shell
:substitutions:
curl -fsSLO https://raw.githubusercontent.com/{{repository}}/{{revision}}/examples/third-party/cert-manager.yaml
:::

In `cert-manager.yaml`, point the images of the three Deployments at your registry.
The highlighted lines are the ones you change or add:

:::{code-block} yaml
:substitutions:
:emphasize-lines: 7,15,23
# Deployment cert-manager-cainjector
spec:
  template:
    spec:
      containers:
      - name: cert-manager-cainjector
        image: registry.example.com/jetstack/cert-manager-cainjector:v{{certManagerVersion}}
---
# Deployment cert-manager
spec:
  template:
    spec:
      containers:
      - name: cert-manager-controller
        image: registry.example.com/jetstack/cert-manager-controller:v{{certManagerVersion}}
---
# Deployment cert-manager-webhook
spec:
  template:
    spec:
      containers:
      - name: cert-manager-webhook
        image: registry.example.com/jetstack/cert-manager-webhook:v{{certManagerVersion}}
:::

::::

:::::

Replace `registry.example.com` with your registry, and apply the manifest:

```shell
kubectl apply --server-side -f=cert-manager.yaml
```

::::::
