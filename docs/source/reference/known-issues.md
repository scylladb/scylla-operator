# Known issues

This page lists known issues, platform-specific caveats, and feature limitations in ScyllaDB Operator. For issues specific to Kubernetes environments, see [Supported Kubernetes environments](releases.md).

## ScyllaDB Pods

### `sidecar-injection` is OOMKilled on ScyllaDB Operator 1.24.0

On ScyllaDB Operator 1.24.0, ScyllaDB Pods can get stuck in `Init:CrashLoopBackOff` on Kubernetes nodes with slow disks. The `sidecar-injection` init container copies a file that's larger than its memory limit. If the disk can't keep up with the copy, the data waiting to be written fills the memory limit, and the container is OOMKilled. The container is restarted until the copy succeeds, which might never happen.

You can hit this whenever a ScyllaDB Pod starts, including when the Pods restart during the upgrade to 1.24.0. To check if a Pod is affected, run:

```shell
kubectl -n=<namespace> get pod/<pod-name> -o=jsonpath='{.status.initContainerStatuses[?(@.name=="sidecar-injection")].lastState.terminated.reason}{"\n"}'
```

It prints `OOMKilled` for an affected Pod.

A fix is planned for ScyllaDB Operator 1.24.1.

**Learn more**: [#1566](https://github.com/scylladb/scylla-operator/issues/1566)

**Workaround**: raise the memory limit of `sidecar-injection` when the Pods are created. On Kubernetes 1.36 or later, you can do it with a [`MutatingAdmissionPolicy`](https://kubernetes.io/docs/reference/access-authn-authz/mutating-admission-policy/):

```shell
kubectl apply --server-side -f=- <<'EOF'
apiVersion: admissionregistration.k8s.io/v1
kind: MutatingAdmissionPolicy
metadata:
  name: scylladb-sidecar-injection-memory
spec:
  failurePolicy: Fail
  reinvocationPolicy: Never
  matchConstraints:
    objectSelector:
      matchLabels:
        scylla-operator.scylladb.com/pod-type: scylladb-node
    resourceRules:
    - apiGroups: [""]
      apiVersions: ["v1"]
      operations: ["CREATE"]
      resources: ["pods"]
  mutations:
  - patchType: ApplyConfiguration
    applyConfiguration:
      expression: >
        Object{
          spec: Object.spec{
            initContainers: [
              Object.spec.initContainers{
                name: "sidecar-injection",
                resources: Object.spec.initContainers.resources{
                  requests: {"memory": "256Mi"},
                  limits: {"memory": "256Mi"}
                }
              }
            ]
          }
        }
---
apiVersion: admissionregistration.k8s.io/v1
kind: MutatingAdmissionPolicyBinding
metadata:
  name: scylladb-sidecar-injection-memory
spec:
  policyName: scylladb-sidecar-injection-memory
EOF
```

On earlier Kubernetes versions, `MutatingAdmissionPolicy` isn't enabled by default. Make the same change with a mutating admission webhook instead.

The policy only applies to new Pods. Delete the Pods that are already stuck, so that they're recreated with the higher limit:

```shell
kubectl -n=<namespace> delete pod/<pod-name>
```

To avoid the issue during the upgrade, create the policy before you upgrade to 1.24.0. Once you run a version with the fix, delete it:

```shell
kubectl delete mutatingadmissionpolicybinding/scylladb-sidecar-injection-memory mutatingadmissionpolicy/scylladb-sidecar-injection-memory
```

## ScyllaDB Monitoring

### Grafana is repeatedly evicted on ScyllaDB Operator 1.23.0

On ScyllaDB Operator 1.23.0, Grafana downloads plugins from grafana.com every time it starts. They exceed the size limit of its data volume, so the kubelet evicts the Grafana Pod, and its replacement starts the download again. The evicted Pods report:

```console
Usage of EmptyDir volume "grafana-storage" exceeds the limit "100Mi".
```

Clusters where Grafana can't reach grafana.com aren't affected. ScyllaDB clusters and Prometheus aren't affected either.

**Solution**: upgrade to ScyllaDB Operator 1.24 or later.

## Platform-specific issues

### TRUNCATE queries fail when hairpinning is disabled

`TRUNCATE` queries require [hairpinning](https://en.wikipedia.org/wiki/Hairpinning) to be enabled on the container network bridge. On some environments this is disabled by default.

**Learn more**: [#163](https://github.com/scylladb/scylla-operator/issues/163)

**Workaround**:

```shell
ip link set <bridge-interface> promisc on
```

### ScyllaDB Manager fails to boot when hairpinning is disabled

If ScyllaDB Manager fails to apply the 8th migration (`008_*`), the cause is the same hairpinning issue. Apply the workaround above.

### EKS: webhook connectivity with custom CNI

On EKS clusters using a custom CNI plugin, webhook connectivity can break because the API server may be unable to reach webhook pods. This is an upstream issue.

**Reference**: [aws/containers-roadmap#1215](https://github.com/aws/containers-roadmap/issues/1215)

### GKE: private clusters require a firewall rule

GKE private clusters restrict communication from the API server to node pods. A firewall rule must be added to allow the API server to reach the webhook pod on the serving port.

**Reference**: [GKE private clusters — add firewall rules](https://cloud.google.com/kubernetes-engine/docs/how-to/latest/network-isolation#add_firewall_rules)
