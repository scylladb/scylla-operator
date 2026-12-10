# Air-gapped installation

You can run ScyllaDB Operator and the workloads it manages with images from a private registry, for example in an air-gapped environment or when your organization only allows images from its own registry.

You copy the images to your registry, point the components at it, and give the Pods credentials for it.
The installation and deployment guides have a **Using private image registry** section in every step that needs a change.
Open it before you run the step's commands.
Each section has a tab for each way of giving the Pods credentials, and choosing a tab selects the same tab in the other sections.

## Choose how Pods get the credentials

:::{list-table}
:widths: 20 45 35
:header-rows: 1

* - Method
  - How it works
  - When to use it
* - **Image pull Secrets**
  - You create an image pull Secret in every namespace where Pods run, and reference it from each component.
  - You can't change how the nodes authenticate to registries, or your platform doesn't support it for your registry, such as OKE with OCI Registry.
* - **Node credentials**
  - The kubelet on each node authenticates to your registry, so every Pod on the node can pull from it.
    You still point the components at your registry, but you don't create image pull Secrets.
  - Your platform connects its nodes to its registry, such as GKE with Artifact Registry or EKS with Amazon ECR, or you manage the kubelet configuration yourself.
* - **OpenShift**
  - Image mirror sets redirect the pulls to your registry, and the global pull secret authenticates them.
    The components keep their default image references.
    [Install on OpenShift](install-on-openshift.md) shows how to set it up.
  - You run OpenShift.
    OLM can't add image pull Secrets to the ScyllaDB Operator Deployments, so this is the only method there.
:::

To set up credentials on the nodes, see your platform's documentation:

- Kubernetes: [kubelet image credential providers](https://kubernetes.io/docs/tasks/administer-cluster/kubelet-credential-provider/).
- GKE: [Artifact Registry access from GKE](https://docs.cloud.google.com/artifact-registry/docs/integrate-gke).
- EKS: [Amazon ECR on Amazon EKS](https://docs.aws.amazon.com/AmazonECR/latest/userguide/ECR_on_EKS.html).

## Follow the guides in order

1. Install ScyllaDB Operator with [GitOps](install-with-gitops.md) or [Helm](install-with-helm.md).
   The first **Using private image registry** section copies the images to your registry.
   The others install cert-manager, ScyllaDB Operator and Prometheus Operator from it, and point the images that ScyllaDB Operator deploys at it.
2. [Configure nodes](../deploy-scylladb/before-you-deploy/configure-nodes.md): install the Local CSI driver from your registry.
3. Deploy a ScyllaDB cluster, as in [Deploy your first cluster](../deploy-scylladb/deploy-your-first-cluster.md) or a [reference deployment](../deploy-scylladb/reference-deployments/index.md).
4. [Install ScyllaDB Manager](../deploy-scylladb/install-scylladb-manager.md).
5. [Set up monitoring](../deploy-scylladb/set-up-monitoring/setup.md).

On OpenShift, follow the **Using private image registry** sections of [Install on OpenShift](install-on-openshift.md), and the **OpenShift** tabs of the deployment guides.

To upgrade, follow the **Using private image registry** sections of [Upgrading ScyllaDB Operator](../upgrade/upgrade-operator.md).

## Related pages

- [Container images](../reference/container-images.md)
