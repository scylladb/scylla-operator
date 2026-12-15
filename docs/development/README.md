# Development guide

This guide covers the details of working on the operator code that [CONTRIBUTING.md](../../CONTRIBUTING.md) leaves out.

- [Running E2E tests locally](e2e-tests-on-kind.md)
- [Configuring Renovate](renovate.md)

## Dependencies

Most of the dependencies are managed by Go modules. Some Makefile targets require additional tools to be installed, and
it's up to the developer to ensure they are available in the environment:

- [yq](https://github.com/mikefarah/yq)
- [jq](https://github.com/jqlang/jq)
- [helm](https://github.com/helm/helm)
- [golangci-lint](https://github.com/golangci/golangci-lint)
- [operator-sdk](https://sdk.operatorframework.io/docs/installation/)
  (**Note:** Until [#6978](https://github.com/operator-framework/operator-sdk/pull/6978) is merged and released, you
  need to use `operator-sdk` from the PR branch; `quay.io/scylladb/scylla-operator-images:golang-1.26` image has it preinstalled)
- [ginkgo](https://onsi.github.io/ginkgo/#getting-started) - for running envtests.
- [podman](https://podman.io/get-started) - for building and running container images.
- [kind](https://kind.sigs.k8s.io/docs/user/quick-start/) - for running local Kubernetes clusters for E2E tests.
