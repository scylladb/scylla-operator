::::::{collapse} Using private image registry: copy the images and prepare the credentials

To install with images from a private registry, you copy the images to your registry and give the Pods credentials for it.
Choose how the Pods get the credentials in the tabs below.
Choosing a tab selects the same tab in the other **Using private image registry** sections.
{doc}`Air-gapped installation </install-operator/air-gapped-installation>` helps you choose.

In the steps, `registry.example.com` is your registry.

:::::{tabs}

::::{group-tab} Image pull Secrets

You need registry credentials in a Docker config JSON file.
The steps create an image pull Secret named `scylladb-registry` from it in every namespace where Pods run.

::::

::::{group-tab} Node credentials

Before you start, set up credentials for your registry on the nodes of your Kubernetes cluster, as your platform describes:

- Kubernetes: [kubelet image credential providers](https://kubernetes.io/docs/tasks/administer-cluster/kubelet-credential-provider/).
- GKE: [Artifact Registry access from GKE](https://docs.cloud.google.com/artifact-registry/docs/integrate-gke).
- EKS: [Amazon ECR on Amazon EKS](https://docs.aws.amazon.com/AmazonECR/latest/userguide/ECR_on_EKS.html).

The steps then only point the components at your registry.

::::

:::::

:::{include} /_snippets/mirror-images.md
:relative-docs: ../
:::

::::::
