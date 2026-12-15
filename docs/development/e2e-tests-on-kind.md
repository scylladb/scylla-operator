# Running E2E tests locally

We use [Kind](https://kind.sigs.k8s.io/) for basic local testing. We rely on a kind with rootless Podman setup, so before
proceeding, make sure your host system is configured accordingly to [Kind Podman rootless guide](https://kind.sigs.k8s.io/docs/user/rootless/).

There's a Makefile target to create a Kind cluster with a local registry, build the operator image from local code, and deploy the full operator stack (cert-manager, prometheus-operator, haproxy-ingress, the operator, and scylla-manager).

To set up the Kind cluster and deploy the operator with its dependencies, run:

```bash
make kind-setup
```

`make kind-setup` is idempotent (that is, can be re-run safely, e.g. to pick up code changes).

Like in CI, the operator and ScyllaDB Manager are installed into namespaces with generated names, such as
`scylla-operator-x7k2p` and `scylla-manager-b4dq9`. Rerunning the setup on the same cluster keeps those namespaces. To
pick the namespaces yourself, set `SO_OPERATOR_NAMESPACE` and `SO_SCYLLADB_MANAGER_NAMESPACE`.

You can skip building the operator image by setting the `SO_IMAGE` environment variable:

```bash
SO_IMAGE="quay.io/scylladb/scylla-operator:latest" make kind-setup
```

When you define `SO_IMAGE` explicitly, the image is copied to the local registry, so podman on your machine has to be able to pull it.
To use an image you built locally, push it to the local registry first and set `SO_IMAGE` to it, e.g. `podman push --tls-verify=false localhost:5001/your-image-name:tag`.
If you don't define `SO_IMAGE`, the image built from local code will be automatically loaded into the Kind cluster, so you don't need to worry about pushing it.

You can then run an E2E suite with `SO_SUITE` set to one of the `kind/*` suites that `go run ./cmd/scylla-operator-tests list-suites` prints, e.g.:

```bash
SO_SUITE=kind/smoke make test-e2e-kind
```

The tests will run against the Kind cluster created in the previous step. A pod running the tests will be created in the `e2e` namespace.

To run specific test cases, use the `SO_FOCUS` environment variable (it accepts [a regexp filtering ginkgo test cases](https://onsi.github.io/ginkgo/#description-based-filtering)). For example: 

```bash
SO_SUITE=kind/smoke SO_FOCUS=".*TestCaseName.*" make test-e2e-kind
```

## Running the multi-datacenter E2E tests locally

The multi-datacenter suite normally runs against a control plane cluster hosting ScyllaDB Manager and several worker
clusters. It can also be run against the single Kind cluster created by `make kind-setup`, where every worker entry
points at that same cluster and the datacenters end up in separate namespaces, joined through external seeds:

```bash
make test-e2e-kind-multi-datacenter
```

`SO_FOCUS` works here too, which is useful while iterating on a single spec:

```bash
SO_FOCUS=".*repair task.*" make test-e2e-kind-multi-datacenter
```

Note that a local run cannot cover the control plane versus worker topology itself, so changes to these tests should
also be verified on a real multi-cluster setup.

## Running the private registry E2E tests locally

The `kind/private-registry` suite checks that the workloads the operator creates pull their images with the pull secrets
they're given. It needs the operator and ScyllaDB Manager, with the images they run, installed from a private registry
that requires credentials. With `SO_KIND_PRIVATE_REGISTRY=true`, the setup starts one next to the Kind cluster, copies
the images to it and installs from it:

```bash
SO_KIND_PRIVATE_REGISTRY=true SO_SUITE=kind/private-registry make test-e2e-kind
```

The setup also points prometheus-operator's default Prometheus and config reloader images at the private registry, so
on such a cluster any Prometheus without the pull secrets fails to pull. Use a separate cluster for the other suites.

## Deleting the Kind cluster

If you ever need to start from a clean state, you can delete the Kind cluster with:

```bash
make kind-teardown
```
