::::{collapse} Using private image registry: mirror the catalog and the images with oc-mirror

Mirror the ScyllaDB Operator catalog and the images that ScyllaDB Operator and its workloads use to your registry with the [oc-mirror plugin v2](https://docs.redhat.com/en/documentation/openshift_container_platform/4.20/html/disconnected_environments/about-installing-oc-mirror-v2).
The ScyllaDB Operator bundle lists only the ScyllaDB Operator image, so the `ImageSetConfiguration` lists the other images in `additionalImages`.
Images that their components reference by tag are listed by tag, and images referenced by digest are listed by digest.

Save the `ImageSetConfiguration`, leaving out the groups of the components you don't install:

:::{code-block} shell
:substitutions:
cat > imageset-config.yaml <<EOF
apiVersion: mirror.openshift.io/v2alpha1
kind: ImageSetConfiguration
mirror:
  operators:
  - catalog: registry.redhat.io/redhat/certified-operator-index:v<openshift-version>
    packages:
    - name: scylladb-operator
      channels:
      - name: stable
        minVersion: {{latestStableVersion}}
        maxVersion: {{latestStableVersion}}
  additionalImages:
  # ScyllaDB clusters and node tuning
  - name: docker.io/scylladb/scylla:{{scyllaDBImageTag}}
  - name: docker.io/scylladb/scylla@{{scyllaDBUtilsImageDigest}}
  - name: docker.io/scylladb/scylla-manager-agent:{{agentVersion}}
  - name: docker.io/scylladb/scylladb-node-exporter@{{scyllaDBNodeExporterImageDigest}}
  # Local CSI driver
  - name: docker.io/scylladb/local-csi-driver@{{localCSIDriverImageDigest}}
  - name: registry.k8s.io/sig-storage/csi-node-driver-registrar@{{csiNodeDriverRegistrarImageDigest}}
  - name: registry.k8s.io/sig-storage/livenessprobe@{{csiLivenessProbeImageDigest}}
  - name: registry.k8s.io/sig-storage/csi-provisioner@{{csiProvisionerImageDigest}}
  # ScyllaDB Manager
  - name: docker.io/scylladb/scylla-manager@{{scyllaDBManagerImageDigest}}
  - name: docker.io/scylladb/scylla-manager-agent@{{scyllaDBManagerAgentImageDigest}}
  # Monitoring with User Workload Monitoring
  - name: docker.io/grafana/grafana:{{grafanaVersion}}
  - name: registry.access.redhat.com/ubi9/ubi@{{bashToolsImageDigest}}
EOF
:::

Replace `<openshift-version>` with the major and minor version of your OpenShift cluster, which `oc get clusterversion` shows.
With User Workload Monitoring, Prometheus is part of the OpenShift platform, so of the monitoring images you only mirror Grafana and the bash tools image.

Mirror the image set to your registry:

```shell
oc mirror --v2 -c imageset-config.yaml --workspace "file://${PWD}/oc-mirror-workspace" docker://registry.example.com
```

Apply the image mirror sets and the `CatalogSource` that oc-mirror generates.
You need both mirror sets, because some images are referenced by tag only, such as Grafana and the ScyllaDB images of a `ScyllaCluster`:

```shell
oc apply -f oc-mirror-workspace/working-dir/cluster-resources/idms-oc-mirror.yaml
oc apply -f oc-mirror-workspace/working-dir/cluster-resources/itms-oc-mirror.yaml
oc apply -f oc-mirror-workspace/working-dir/cluster-resources/cs-certified-operator-index-*.yaml
```

oc-mirror names the `CatalogSource` after the catalog and its tag, and creates it in the `openshift-marketplace` namespace.
Print its name, which the installation steps use:

```shell
oc get -f oc-mirror-workspace/working-dir/cluster-resources/cs-certified-operator-index-*.yaml -o=jsonpath='{.metadata.name}{"\n"}'
```

::::
