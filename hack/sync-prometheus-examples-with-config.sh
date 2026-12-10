#!/usr/bin/env bash
#
# Copyright (C) 2026 ScyllaDB
#
# This script sets the version of the example Prometheus manifests to the Prometheus version from
# assets/config/config.yaml, which ScyllaDB Operator uses in the Managed Prometheus mode, so that the External mode
# examples run the same version.

set -euxEo pipefail
shopt -s inherit_errexit

readonly script_dir="$( realpath "$( dirname "${BASH_SOURCE[0]}" )" )"

source "${script_dir}/lib/assets.sh"

if [[ "$#" -ne 1 ]]; then
  echo -e "Invalid arguments.\nUsage: ${0} <examples_dir>" >&2
  exit 1
fi

examples_dir="${1}"

prometheus_version="$( get-config '.operator.prometheusVersion' )"

# Replace the line instead of editing the manifests with yq, which would move the comments that the docs use as include
# markers.
for manifest in "${examples_dir}"/monitoring/v1alpha1/{prometheus,multi-cluster.prometheus}.yaml; do
  sed -i -E "s/^(  version: ).*$/\1\"${prometheus_version}\"/" "${manifest}"
  prometheus_version="${prometheus_version}" yq -e '.spec.version == env(prometheus_version)' "${manifest}" > /dev/null
done
