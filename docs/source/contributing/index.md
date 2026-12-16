# Contributing to ScyllaDB Operator

ScyllaDB Operator is an open-source project. Contributions of all kinds are welcome — bug reports, documentation improvements, feature requests, and code.

## Getting started

Before contributing, read the [CONTRIBUTING.md](https://github.com/scylladb/scylla-operator/blob/master/CONTRIBUTING.md) file in the repository root.
It covers the contribution workflow (fork → branch → PR), coding conventions, and commit and changelog requirements,
and links to the development guide for setting up a development environment and running the tests on a local `kind` cluster.

## Reporting issues

Report issues on the [GitHub issue tracker](https://github.com/scylladb/scylla-operator/issues).

Before opening a new issue:
1. Search existing issues to avoid duplicates.
2. Include the Operator version (`kubectl -n scylla-operator get deployment scylla-operator -o jsonpath='{.spec.template.spec.containers[0].image}'`).
3. Attach a [debugging information archive](../troubleshoot/collect-debugging-information/index.md) if the issue is a runtime problem.

## Related pages

- [CONTRIBUTING.md](https://github.com/scylladb/scylla-operator/blob/master/CONTRIBUTING.md) — contributor guide
- [GitHub repository](https://github.com/scylladb/scylla-operator)
