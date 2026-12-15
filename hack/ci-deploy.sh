#!/usr/bin/env bash
#
# Copyright (C) 2021 ScyllaDB
#
# This script deploys scylla-operator and scylla-manager.
# Usage: ${0} <operator_image_ref>

set -euxEo pipefail
shopt -s inherit_errexit

source "$( dirname "${BASH_SOURCE[0]}" )/lib/bash.sh"
source "$( dirname "${BASH_SOURCE[0]}" )/lib/kube.sh"
source "$( dirname "${BASH_SOURCE[0]}" )/lib/install.sh"

if [[ "$#" -ne 1 ]]; then
  echo "Missing arguments.\nUsage: ${0} <operator_image_ref>" > /dev/stderr
  exit 1
fi

OPERATOR_IMAGE_REF="${1}"
export OPERATOR_IMAGE_REF

for image_ref in "${SCYLLADB_IMAGE_REF:-}" "${SCYLLADB_MANAGER_IMAGE_REF:-}" "${SCYLLADB_MANAGER_AGENT_IMAGE_REF:-}" "${SCYLLADB_NODE_EXPORTER_IMAGE_REF:-}" "${GRAFANA_IMAGE_REF:-}" "${BASH_TOOLS_IMAGE_REF:-}" "${PROMETHEUS_CONFIG_RELOADER_IMAGE_REF:-}"; do
  if [[ -n "${image_ref}" ]]; then
    validate-image-ref "${image_ref}"
  fi
done

trap cleanup-bg-jobs-on-exit EXIT

ARTIFACTS=${ARTIFACTS:-$( mktemp -d )}

if [ -z "${ARTIFACTS_DEPLOY_DIR+x}" ]; then
  ARTIFACTS_DEPLOY_DIR=${ARTIFACTS}/deploy
fi

SO_DISABLE_SCYLLADB_MANAGER_DEPLOYMENT=${SO_DISABLE_SCYLLADB_MANAGER_DEPLOYMENT:-false}

mkdir -p "${ARTIFACTS_DEPLOY_DIR}/prometheus-operator"

if [[ -n "${SO_DISABLE_PROMETHEUS_OPERATOR:-}" ]]; then
  echo "Skipping copying prometheus-operator manifests to ${ARTIFACTS_DEPLOY_DIR}"
else
  cp ./examples/third-party/prometheus-operator.yaml "${ARTIFACTS_DEPLOY_DIR}/prometheus-operator.yaml"

  # The Prometheus Pods run images prometheus-operator picks, not the ScyllaDBMonitoring, so pointing them elsewhere
  # takes prometheus-operator's flags.
  prometheus_operator_args='select(.kind == "Deployment" and .metadata.name == "prometheus-operator") | .spec.template.spec.containers[] | select(.name == "prometheus-operator") | .args'
  if [[ -n "${PROMETHEUS_CONFIG_RELOADER_IMAGE_REF:-}" ]]; then
    yq e --inplace "(${prometheus_operator_args}) |= map(select(test(\"^--prometheus-config-reloader=\") | not)) + [\"--prometheus-config-reloader=\" + strenv(PROMETHEUS_CONFIG_RELOADER_IMAGE_REF)]" "${ARTIFACTS_DEPLOY_DIR}/prometheus-operator.yaml"
  fi
  if [[ -n "${PROMETHEUS_DEFAULT_BASE_IMAGE:-}" ]]; then
    yq e --inplace "(${prometheus_operator_args}) |= map(select(test(\"^--prometheus-default-base-image=\") | not)) + [\"--prometheus-default-base-image=\" + strenv(PROMETHEUS_DEFAULT_BASE_IMAGE)]" "${ARTIFACTS_DEPLOY_DIR}/prometheus-operator.yaml"
  fi
fi

if [[ "${SO_ENABLE_OPENSHIFT_USER_WORKLOAD_MONITORING:-}" == "true" ]]; then
  echo "Enabling OpenShift User Workload Monitoring"
  cp ./hack/.ci/manifests/namespaces/openshift-monitoring/openshift-uwm.cm.yaml "${ARTIFACTS_DEPLOY_DIR}/"
else
  echo "Skipping enabling OpenShift User Workload Monitoring"
fi

cp ./examples/third-party/haproxy-ingress.yaml "${ARTIFACTS_DEPLOY_DIR}/haproxy-ingress.yaml"

# Do not install prometheus-operator if the platform already has it (e.g., OpenShift).
if [[ -n "${SO_DISABLE_PROMETHEUS_OPERATOR:-}" ]]; then
  echo "Skipping prometheus-operator deployment"
else
  kubectl_create -n prometheus-operator -f "${ARTIFACTS_DEPLOY_DIR}/prometheus-operator.yaml"
fi

if [[ "${SO_ENABLE_OPENSHIFT_USER_WORKLOAD_MONITORING:-}" == "true" ]]; then
  kubectl_create -f "${ARTIFACTS_DEPLOY_DIR}/openshift-uwm.cm.yaml"
fi

kubectl_create -n haproxy-ingress -f "${ARTIFACTS_DEPLOY_DIR}/haproxy-ingress.yaml"

install-operator "$( realpath "$( dirname "${BASH_SOURCE[0]}" )/../" )"

# Wait for operator and webhook server to roll out.
# The waits are retried because connecting to the API server can transiently exceed kubectl's 10s TLS handshake timeout.
wait-for-object-creation "${SO_OPERATOR_NAMESPACE}" deployment.apps/scylla-operator 5m
kubectl_retry 5m -n "${SO_OPERATOR_NAMESPACE}" rollout status --timeout=5m deployment.apps/scylla-operator
wait-for-object-creation "${SO_OPERATOR_NAMESPACE}" deployment.apps/webhook-server 5m
kubectl_retry 5m -n "${SO_OPERATOR_NAMESPACE}" rollout status --timeout=5m deployment.apps/webhook-server

# Manager needs scylla CRD registered
wait-for-object-creation "${SO_OPERATOR_NAMESPACE}" crd/scyllaclusters.scylla.scylladb.com 5m
kubectl_retry 5m wait --for condition=established --timeout=5m crd/scyllaclusters.scylla.scylladb.com

kubectl wait --for condition=established crd/scyllaoperatorconfigs.scylla.scylladb.com

# NodeConfig tunes the nodes with the utils image from the ScyllaOperatorConfig status, so it has to be set before
# the NodeConfig is created.
cp ./hack/.ci/manifests/cluster/scyllaoperatorconfig.yaml "${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
if [[ -n "${SCYLLADB_IMAGE_REF:-}" ]]; then
  yq e --inplace '.spec.scyllaUtilsImage = strenv(SCYLLADB_IMAGE_REF)' "${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
fi
if [[ -n "${SCYLLADB_NODE_EXPORTER_IMAGE_REF:-}" ]]; then
  yq e --inplace '.spec.scyllaDBNodeExporterImage = strenv(SCYLLADB_NODE_EXPORTER_IMAGE_REF)' "${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
fi
if [[ -n "${GRAFANA_IMAGE_REF:-}" ]]; then
  yq e --inplace '.spec.unsupportedGrafanaImageOverride = strenv(GRAFANA_IMAGE_REF)' "${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
fi
if [[ -n "${BASH_TOOLS_IMAGE_REF:-}" ]]; then
  yq e --inplace '.spec.unsupportedBashToolsImageOverride = strenv(BASH_TOOLS_IMAGE_REF)' "${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
fi
kubectl_apply -f="${ARTIFACTS_DEPLOY_DIR}/scyllaoperatorconfig.yaml"
if [[ -n "${SCYLLADB_IMAGE_REF:-}" ]]; then
  kubectl wait --for=jsonpath='{.status.scyllaDBUtilsImage}'="${SCYLLADB_IMAGE_REF}" --timeout=1m scyllaoperatorconfig/cluster
fi
if [[ -n "${SCYLLADB_NODE_EXPORTER_IMAGE_REF:-}" ]]; then
  kubectl wait --for=jsonpath='{.status.scyllaDBNodeExporterImage}'="${SCYLLADB_NODE_EXPORTER_IMAGE_REF}" --timeout=1m scyllaoperatorconfig/cluster
fi
if [[ -n "${GRAFANA_IMAGE_REF:-}" ]]; then
  kubectl wait --for=jsonpath='{.status.grafanaImage}'="${GRAFANA_IMAGE_REF}" --timeout=1m scyllaoperatorconfig/cluster
fi
if [[ -n "${BASH_TOOLS_IMAGE_REF:-}" ]]; then
  kubectl wait --for=jsonpath='{.status.bashToolsImage}'="${BASH_TOOLS_IMAGE_REF}" --timeout=1m scyllaoperatorconfig/cluster
fi

if [[ -z "${SO_NODECONFIG_PATH:-}" ]]; then
  echo "Skipping NodeConfig creation"
else
  kubectl_create -f="${SO_NODECONFIG_PATH}"
  kubectl wait --for='condition=Reconciled' --timeout=10m -f="${SO_NODECONFIG_PATH}"
fi

if [[ -z "${SO_CSI_DRIVER_PATH:-}" ]]; then
  echo "Skipping CSI driver creation"
else
  kubectl_create -n=local-csi-driver -f="${SO_CSI_DRIVER_PATH}"
  kubectl -n=local-csi-driver rollout status daemonset.apps/local-csi-driver
fi

if [[ "${SO_DISABLE_SCYLLADB_MANAGER_DEPLOYMENT}" == "true" ]]; then
  echo "Skipping ScyllaDBManager deployment"
else
  install-scylladb-manager "$( realpath "$( dirname "${BASH_SOURCE[0]}" )/../" )"

  kubectl -n="${SO_SCYLLADB_MANAGER_NAMESPACE}" wait --timeout=10m --for='condition=Progressing=False' --for='condition=Degraded=False' --for='condition=Available=True' scyllaclusters.scylla.scylladb.com/scylla-manager-cluster
  kubectl -n="${SO_SCYLLADB_MANAGER_NAMESPACE}" rollout status --timeout=10m deployment.apps/scylla-manager
fi

# The default backend is pinned to an amd64-only image, so its rollout can't complete on arm64 clusters and isn't
# waited for. It only answers requests that match no Ingress and nothing in the suites needs it.
# TODO: put deploy/ingress-default-backend back once https://scylladb.atlassian.net/browse/OPERATOR-451 is fixed.
kubectl -n haproxy-ingress rollout status --timeout=5m deployment.apps/haproxy-ingress deploy/prometheus

kubectl wait --for condition=established crd/nodeconfigs.scylla.scylladb.com
kubectl wait --for condition=established crd/scylladbmonitorings.scylla.scylladb.com

if [[ -n "${SO_DISABLE_PROMETHEUS_OPERATOR:-}" ]]; then
  echo "Skipping waiting for prometheus-operator"
else
  kubectl wait --for condition=established crd/{prometheuses,prometheusrules,servicemonitors}.monitoring.coreos.com
  kubectl -n=prometheus-operator rollout status deploy/prometheus-operator
fi
