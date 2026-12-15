#!/usr/bin/env bash
#
# Copyright (C) 2025 ScyllaDB
#

set -euExo pipefail
shopt -s inherit_errexit

source "$( dirname "${BASH_SOURCE[0]}" )/../lib/bash.sh"

# The operator is installed into a namespace with a generated name, so that every suite runs against an operator
# outside its default namespace.
SO_OPERATOR_NAMESPACE="${SO_OPERATOR_NAMESPACE:-$( generate-name scylla-operator- )}"
export SO_OPERATOR_NAMESPACE

# ScyllaDB Manager is installed into a namespace with a generated name too, for the same reason.
SO_SCYLLADB_MANAGER_NAMESPACE="${SO_SCYLLADB_MANAGER_NAMESPACE:-$( generate-name scylla-manager- )}"
export SO_SCYLLADB_MANAGER_NAMESPACE

crypto_key_buffer_size_multiplier=1
if [[ -n "${SO_E2E_PARALLELISM:-}" && "${SO_E2E_PARALLELISM}" -ne 0 ]]; then
  crypto_key_buffer_size_multiplier="${SO_E2E_PARALLELISM}"
fi

SO_CRYPTO_KEY_BUFFER_SIZE_MIN="${SO_CRYPTO_KEY_BUFFER_SIZE_MIN:-$(( 6 * "${crypto_key_buffer_size_multiplier}" ))}"
export SO_CRYPTO_KEY_BUFFER_SIZE_MIN
SO_CRYPTO_KEY_BUFFER_SIZE_MAX="${SO_CRYPTO_KEY_BUFFER_SIZE_MAX:-$(( 10 * "${crypto_key_buffer_size_multiplier}" ))}"
export SO_CRYPTO_KEY_BUFFER_SIZE_MAX

SCYLLA_OPERATOR_FEATURE_GATES="${SCYLLA_OPERATOR_FEATURE_GATES:-AllAlpha=true,AllBeta=true}"
export SCYLLA_OPERATOR_FEATURE_GATES

SO_SCYLLACLUSTER_STORAGECLASS_NAME="${SO_SCYLLACLUSTER_STORAGECLASS_NAME=scylladb-local-xfs}"
export SO_SCYLLACLUSTER_STORAGECLASS_NAME

# Node tuning runs in a namespace with a generated name, so that the suites don't rely on the default one.
SO_NODE_TUNING_NAMESPACE="${SO_NODE_TUNING_NAMESPACE:-scylla-operator-node-tuning-$( printf '%05x' "$(( (RANDOM << 15 | RANDOM) & 0xfffff ))" )}"
export SO_NODE_TUNING_NAMESPACE

