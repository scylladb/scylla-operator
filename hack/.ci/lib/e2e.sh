#!/usr/bin/env bash
#
# Copyright (C) 2024 ScyllaDB
#

set -euExo pipefail
shopt -s inherit_errexit

source "$( dirname "${BASH_SOURCE[0]}" )/../../lib/bash.sh"
source "$( dirname "${BASH_SOURCE[0]}" )/../../lib/kube.sh"

# The worker maps describe the clusters of a multi-datacenter setup. Each one comes in a WORKER_* environment variable as
# `<cluster_identifier>=<value>,...`, the format of the corresponding `--worker-*` flag of scylla-operator-tests, and is
# parsed into an associative array of the same name in lowercase when this file is sourced. The variables are the only
# input; the arrays are internal and are overwritten on sourcing, so they can't be filled any other way.
# Every file path entry must have a distinct basename within its map, which is used as the Secret key and to derive the
# in-container path.

# parse-worker-map parses a worker map passed in an environment variable into an associative array.
# $1 - name of the associative array to fill
# $2 - name of the environment variable holding the map, possibly unset or empty
function parse-worker-map {
  local -n map="${1}"
  local entries kv
  IFS=',' read -r -a entries <<< "${!2:-}"
  for kv in "${entries[@]}"; do
    if [[ ! "${kv}" =~ ^[^=]+=.+$ ]]; then
      echo "Invalid ${2} entry '${kv}', expected '<cluster_identifier>=<value>'" >&2
      exit 2
    fi
    map["${kv%%=*}"]="${kv#*=}"
  done
}

# WORKER_KUBECONFIGS maps worker cluster identifiers to their kubeconfig paths. The control plane cluster is expected to
# be listed among the workers as well, so that the specs can run a datacenter, with the object storage settings of its
# worker entry, next to ScyllaDB Manager.
declare -gA worker_kubeconfigs=()
parse-worker-map worker_kubeconfigs WORKER_KUBECONFIGS

# WORKER_OBJECT_STORAGE_BUCKETS maps worker cluster identifiers to their object storage bucket names.
declare -gA worker_object_storage_buckets=()
parse-worker-map worker_object_storage_buckets WORKER_OBJECT_STORAGE_BUCKETS

# WORKER_S3_CREDENTIALS_PATHS maps worker cluster identifiers to their S3 credentials file paths.
declare -gA worker_s3_credentials_paths=()
parse-worker-map worker_s3_credentials_paths WORKER_S3_CREDENTIALS_PATHS

# WORKER_S3_AGENT_CONFIG_PATHS maps worker cluster identifiers to custom Scylla Manager Agent config files for their S3
# buckets, e.g. an endpoint override for MinIO. It is optional.
declare -gA worker_s3_agent_config_paths=()
parse-worker-map worker_s3_agent_config_paths WORKER_S3_AGENT_CONFIG_PATHS

# WORKER_GCS_SERVICE_ACCOUNT_CREDENTIALS_PATHS maps worker cluster identifiers to their GCS service account credentials
# file paths.
declare -gA worker_gcs_service_account_credentials_paths=()
parse-worker-map worker_gcs_service_account_credentials_paths WORKER_GCS_SERVICE_ACCOUNT_CREDENTIALS_PATHS

# KUBECONFIG is the kubeconfig file used to connect to the cluster.
# In multi-datacenter setups, it is the control plane cluster kubeconfig.
if [ -z "${KUBECONFIG+x}" ]; then
  echo "KUBECONFIG can't be empty" > /dev/stderr
  exit 2
fi

# run-deploy-script-in-all-clusters runs the deployment script in all clusters.
# In a single-datacenter setup, it deploys the operator stack in the only cluster using the KUBECONFIG environment variable.
# In a multi-datacenter setup, it runs in the control plane cluster using the KUBECONFIG environment variable, and in all worker clusters listed in WORKER_KUBECONFIGS.
# $1 - deployment script path
function run-deploy-script-in-all-clusters {
  if [ -z "${1+x}" ]; then
    echo -e "Missing deployment script path.\nUsage: ${FUNCNAME[0]} deployment_script_path" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_IMAGE+x}" ]; then
    echo "SO_IMAGE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${ARTIFACTS+x}" ]; then
    echo "ARTIFACTS can't be empty" > /dev/stderr
    exit 2
  fi

  ARTIFACTS_DEPLOY_DIR="${ARTIFACTS}/deploy/cluster" \
  timeout --foreground -v 10m "${1}" "${SO_IMAGE}" &
  ci_deploy_bg_pids=( $! )

  for name in "${!worker_kubeconfigs[@]}"; do
    if [[ "${worker_kubeconfigs[$name]}" == "${KUBECONFIG}" ]]; then
      # Skip if the control plane cluster is also among the worker clusters.
      worker_as_control_plane="${name}"
      continue
    fi

    KUBECONFIG="${worker_kubeconfigs[$name]}" \
    ARTIFACTS_DEPLOY_DIR="${ARTIFACTS}/deploy/workers/${name}" \
    SO_DISABLE_SCYLLADB_MANAGER_DEPLOYMENT=true \
    timeout --foreground -v 10m "${1}" "${SO_IMAGE}" &
    ci_deploy_bg_pids+=( $! )
  done

  for pid in "${ci_deploy_bg_pids[@]}"; do
    wait "${pid}"
  done

  if [[ -n "${worker_as_control_plane+x}" ]]; then
    mkdir -p "${ARTIFACTS}/deploy/workers"
    cp -r ${REENTRANT:+-f} "${ARTIFACTS}/deploy/cluster" "${ARTIFACTS}/deploy/workers/${worker_as_control_plane}"
  fi
}

# gather-artifacts is a self sufficient function that collects artifacts without depending on any external objects.
# $1- target directory
function gather-artifacts {
  if [ -z "${1+x}" ]; then
    echo -e "Missing target directory.\nUsage: ${FUNCNAME[0]} target_directory" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_IMAGE+x}" ]; then
    echo "SO_IMAGE can't be empty" > /dev/stderr
    exit 2
  fi

  kubectl create namespace gather-artifacts --dry-run=client -o=yaml | kubectl_apply -f=-
  kubectl create clusterrolebinding gather-artifacts --clusterrole=cluster-admin --serviceaccount=gather-artifacts:default --dry-run=client -o=yaml | kubectl_apply -f=-
  kubectl create -n=gather-artifacts pdb must-gather --selector='app=must-gather' --max-unavailable=0 --dry-run=client -o=yaml | kubectl_apply -f=-
  # Wait until SA is created - eliminates an existing race condition; there is a potential further race if
  # RBAC is not yet propagated to k8s API servers - in which case more hardening is due.
  kubectl -n=gather-artifacts wait --for=jsonpath='{.metadata.name}'=default serviceaccount/default --timeout=60s

  kubectl_create -n=gather-artifacts -f=- <<EOF
apiVersion: v1
kind: Pod
metadata:
  labels:
    app: must-gather
  name: must-gather
spec:
  restartPolicy: Never
  containers:
  - name: wait-for-artifacts
    command:
    - /usr/bin/sleep
    - infinity
    image: "${SO_IMAGE}"
    imagePullPolicy: Always
    volumeMounts:
    - name: artifacts
      mountPath: /tmp/artifacts
  - name: must-gather
    args:
    - must-gather
    - --all-resources
    # PackageManifests (OpenShift/OLM) are huge (hundreds of files per namespace) and irrelevant to e2e debugging.
    - --exclude-resource=PackageManifest.packages.operators.coreos.com
    - --loglevel=2
    - --dest-dir=/tmp/artifacts
    image: "${SO_IMAGE}"
    imagePullPolicy: Always
    volumeMounts:
    - name: artifacts
      mountPath: /tmp/artifacts
  volumes:
  - name: artifacts
    emptyDir: {}
EOF
  kubectl -n=gather-artifacts wait --timeout=300s --for=condition=Ready pod/must-gather ||
    kubectl -n gather-artifacts describe pod must-gather && \
    kubectl -n gather-artifacts logs pod/must-gather --all-containers=true

  exit_code="$( wait-for-container-exit-with-logs gather-artifacts must-gather must-gather )"

  kubectl_cp -n=gather-artifacts -c=wait-for-artifacts must-gather:/tmp/artifacts "${1}"

  ls -l "${1}"

  # The artifacts are already collected, so a transient API error (e.g. a TLS handshake timeout) while cleaning up must
  # not fail the caller under errexit.
  kubectl -n=gather-artifacts delete pod/must-gather --wait=false || echo "kubectl delete failed, leaving the must-gather pod behind" > /dev/stderr

  if [[ "${exit_code}" -ne "0" ]]; then
    echo "Collecting artifacts using must-gather failed"
    exit "${exit_code}"
  fi
}

function gather-artifacts-on-exit {
  ec=$?

  gather-artifacts "${ARTIFACTS}/must-gather/cluster" &
  gather_artifacts_bg_pids=( $! )

  for name in "${!worker_kubeconfigs[@]}"; do
    if [[ "${worker_kubeconfigs[$name]}" == "${KUBECONFIG}" ]]; then
      # Skip if the control plane cluster is also among the worker clusters.
      worker_as_control_plane="${name}"
      continue
    fi

    KUBECONFIG="${worker_kubeconfigs[$name]}" gather-artifacts "${ARTIFACTS}/must-gather/workers/${name}" &
    gather_artifacts_bg_pids+=( $! )
  done

  for pid in "${gather_artifacts_bg_pids[@]}"; do
    wait "${pid}"
  done

  if [[ -n "${worker_as_control_plane+x}" ]]; then
    mkdir -p "${ARTIFACTS}/must-gather/workers"
    cp -r ${REENTRANT:+-f} "${ARTIFACTS}/must-gather/cluster" "${ARTIFACTS}/must-gather/workers/${worker_as_control_plane}"
  fi

  cleanup-bg-jobs "${ec}"
}

function gracefully-shutdown-e2es {
  kubectl -n e2e exec e2e -c e2e -- bash -euEo pipefail -O inherit_errexit -c 'kill -s SIGINT $(pidof scylla-operator-tests)' || true
  kubectl_cp -n=e2e e2e:/tmp/artifacts -c=wait-for-artifacts "${ARTIFACTS}" || true
}

function apply-e2e-workarounds-in-all-clusters {
  apply-e2e-workarounds

  for name in "${!worker_kubeconfigs[@]}"; do
    if [[ "${worker_kubeconfigs[$name]}" == "${KUBECONFIG}" ]]; then
      # Skip if the control plane cluster is also among the worker clusters.
      continue
    fi

    KUBECONFIG="${worker_kubeconfigs[$name]}" apply-e2e-workarounds
  done
}

function apply-e2e-workarounds {
  # Allow admin to use ephemeralcontainers
  kubectl_create -f=- <<EOF
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: scylladb-e2e:hotfixes
  labels:
    rbac.authorization.k8s.io/aggregate-to-admin: "true"
rules:
- apiGroups:
  - ""
  resources:
  - pods/ephemeralcontainers
  verbs:
  - patch
EOF
}

function run-e2e {
  if [ -z "${SO_SUITE+x}" ]; then
    echo "SO_SUITE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_IMAGE+x}" ]; then
    echo "SO_IMAGE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_NODE_TUNING_NAMESPACE:-}" ]; then
    echo "SO_NODE_TUNING_NAMESPACE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_SCYLLACLUSTER_NODE_SERVICE_TYPE+x}" ]; then
    echo "SO_SCYLLACLUSTER_NODE_SERVICE_TYPE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_SCYLLACLUSTER_NODES_BROADCAST_ADDRESS_TYPE+x}" ]; then
    echo "SO_SCYLLACLUSTER_NODES_BROADCAST_ADDRESS_TYPE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_SCYLLACLUSTER_CLIENTS_BROADCAST_ADDRESS_TYPE+x}" ]; then
    echo "SO_SCYLLACLUSTER_CLIENTS_BROADCAST_ADDRESS_TYPE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_SCYLLACLUSTER_STORAGECLASS_NAME+x}" ]; then
    echo "SO_SCYLLACLUSTER_STORAGECLASS_NAME can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_OPERATOR_NAMESPACE:-}" ]; then
    echo "SO_OPERATOR_NAMESPACE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${SO_SCYLLADB_MANAGER_NAMESPACE:-}" ]; then
    echo "SO_SCYLLADB_MANAGER_NAMESPACE can't be empty" > /dev/stderr
    exit 2
  fi

  if [ -z "${ARTIFACTS+x}" ]; then
    echo "ARTIFACTS can't be empty" > /dev/stderr
    exit 2
  fi

  SO_SKIPPED_TESTS="${SO_SKIPPED_TESTS:-}"
  FIELD_MANAGER="${FIELD_MANAGER:-run-e2e-script}"
  SO_BUCKET_NAME="${SO_BUCKET_NAME:-}"
  SO_E2E_PARALLELISM="${SO_E2E_PARALLELISM:-0}"
  SO_E2E_TIMEOUT="${SO_E2E_TIMEOUT:-24h}"
  SO_WAIT_FOR_E2E_POD_DELETE="${SO_WAIT_FOR_E2E_POD_DELETE:-false}"
  SCYLLADB_IMAGE_REF="${SCYLLADB_IMAGE_REF:-}"
  SCYLLADB_MANAGER_AGENT_IMAGE_REF="${SCYLLADB_MANAGER_AGENT_IMAGE_REF:-}"
  SCYLLADB_UPDATE_FROM_IMAGE_REF="${SCYLLADB_UPDATE_FROM_IMAGE_REF:-}"
  SCYLLADB_UPGRADE_FROM_IMAGE_REF="${SCYLLADB_UPGRADE_FROM_IMAGE_REF:-}"

  kubectl create namespace e2e --dry-run=client -o=yaml | kubectl_create -f=-
  kubectl create clusterrolebinding e2e --clusterrole=cluster-admin --serviceaccount=e2e:default --dry-run=client -o=yaml | kubectl_create -f=-
  kubectl create -n=e2e pdb my-pdb --selector='app=e2e' --min-available=1 --dry-run=client -o=yaml | kubectl_create -f=-

  # Create a Secret with the main cluster's kubeconfig.
  # If there's IN_CLUSTER_KUBECONFIG set, it will be used instead of KUBECONFIG as a source file for the secret.
  KUBECONFIG_SECRET_SOURCE="${KUBECONFIG}"
  if [[ -n "${IN_CLUSTER_KUBECONFIG+x}" ]]; then
    KUBECONFIG_SECRET_SOURCE="${IN_CLUSTER_KUBECONFIG}"
  fi

  kubectl create -n=e2e secret generic kubeconfig --from-file=kubeconfig="${KUBECONFIG_SECRET_SOURCE}" --dry-run=client -o=yaml | kubectl_create -f=-

  # Create a Secret including _all_ workers' kubeconfigs (including the main cluster's kubeconfig if present in WORKER_KUBECONFIGS).
  kubectl create -n=e2e secret generic worker-kubeconfigs ${worker_kubeconfigs[@]/#/--from-file=} --dry-run=client -o=yaml | kubectl_create -f=-
  # Build a comma-separated string following a `<cluster_identifier>=<kubeconfig_path_in_container>` format expected by `--worker-kubeconfigs` flag.
  worker_kubeconfigs_in_container_paths=$(
    res=()
    for key in "${!worker_kubeconfigs[@]}"; do
      basename="${worker_kubeconfigs[$key]##*/}"
      in_container_path="${basename/#//var/run/secrets/worker-kubeconfigs/}"
      res+=( "${key}=${in_container_path}" )
    done
    IFS=','
    echo "${res[*]}"
  )

  gcs_sa_in_container_path=""
  if [[ -n "${SO_GCS_SERVICE_ACCOUNT_CREDENTIALS_PATH:-}" ]]; then
    gcs_sa_in_container_path=/var/run/secrets/gcs-service-account-credentials/gcs-service-account.json
    kubectl create -n=e2e secret generic gcs-service-account-credentials --from-file=gcs-service-account.json="${SO_GCS_SERVICE_ACCOUNT_CREDENTIALS_PATH}" --dry-run=client -o=yaml | kubectl_create -f=-
  else
    kubectl create -n=e2e secret generic gcs-service-account-credentials --dry-run=client -o=yaml | kubectl_create -f=-
  fi

  s3_credentials_in_container_path=""
  if [[ -n "${SO_S3_CREDENTIALS_PATH+x}" ]]; then
    s3_credentials_in_container_path=/var/run/secrets/s3-credentials/credentials
    kubectl create -n=e2e secret generic s3-credentials --from-file=credentials="${SO_S3_CREDENTIALS_PATH}" --dry-run=client -o=yaml | kubectl_create -f=-
  else
    kubectl create -n=e2e secret generic s3-credentials --dry-run=client -o=yaml | kubectl_create -f=-
  fi

  if [[ -n "${SO_S3_AGENT_CONFIG_PATH+x}" ]]; then
    agent_config_in_container_path=/var/run/secrets/agent-config/agent-config.yaml
    kubectl create -n=e2e secret generic agent-config --from-file=agent-config.yaml="${SO_S3_AGENT_CONFIG_PATH}" --dry-run=client -o=yaml | kubectl_create -f=-
  else
    kubectl create -n=e2e secret generic agent-config --dry-run=client -o=yaml | kubectl_create -f=-
    agent_config_in_container_path=""
  fi

  private_registry_docker_config_in_container_path=""
  if [[ -n "${SO_PRIVATE_REGISTRY_DOCKER_CONFIG_PATH:-}" ]]; then
    private_registry_docker_config_in_container_path=/var/run/secrets/private-registry/config.json
    kubectl create -n=e2e secret generic private-registry --from-file=config.json="${SO_PRIVATE_REGISTRY_DOCKER_CONFIG_PATH}" --dry-run=client -o=yaml | kubectl_create -f=-
  else
    kubectl create -n=e2e secret generic private-registry --dry-run=client -o=yaml | kubectl_create -f=-
  fi

  # Build a comma-separated string following a `<cluster_identifier>=<bucket_name>` format expected by `--worker-object-storage-buckets` flag.
  worker_object_storage_buckets_arg=$(
    res=()
    for key in "${!worker_object_storage_buckets[@]}"; do
      res+=( "${key}=${worker_object_storage_buckets[$key]}" )
    done
    IFS=','
    echo "${res[*]}"
  )

  # Create a Secret including workers' S3 credentials files.
  kubectl create -n=e2e secret generic worker-s3-credentials ${worker_s3_credentials_paths[@]/#/--from-file=} --dry-run=client -o=yaml | kubectl_create -f=-
  # Build a comma-separated string following a `<cluster_identifier>=<s3_credentials_path_in_container>` format expected by `--worker-s3-credentials-file-paths` flag.
  worker_gcs_sa_in_container_paths=$(
    res=()
    for key in "${!worker_gcs_service_account_credentials_paths[@]}"; do
      basename="${worker_gcs_service_account_credentials_paths[$key]##*/}"
      in_container_path="/var/run/secrets/worker-gcs-service-account-credentials/${basename}"
      res+=( "${key}=${in_container_path}" )
    done
    IFS=','
    echo "${res[*]}"
  )

  # Create a Secret including workers' GCS service account credentials files.
  kubectl create -n=e2e secret generic worker-gcs-service-account-credentials ${worker_gcs_service_account_credentials_paths[@]/#/--from-file=} --dry-run=client -o=yaml | kubectl_create -f=-
  # Build a comma-separated string following a `<cluster_identifier>=<gcs_service_account_path_in_container>` format expected by `--worker-gcs-service-account-key-paths` flag.
  worker_s3_credentials_in_container_paths=$(
    res=()
    for key in "${!worker_s3_credentials_paths[@]}"; do
      basename="${worker_s3_credentials_paths[$key]##*/}"
      in_container_path="/var/run/secrets/worker-s3-credentials/${basename}"
      res+=( "${key}=${in_container_path}" )
    done
    IFS=','
    echo "${res[*]}"
  )

  # Create a Secret including workers' custom Scylla Manager Agent config files.
  kubectl create -n=e2e secret generic worker-s3-agent-configs ${worker_s3_agent_config_paths[@]/#/--from-file=} --dry-run=client -o=yaml | kubectl_create -f=-
  # Build a comma-separated string following a `<cluster_identifier>=<agent_config_path_in_container>` format expected by `--worker-s3-agent-config-paths` flag.
  worker_s3_agent_configs_in_container_paths=$(
    res=()
    for key in "${!worker_s3_agent_config_paths[@]}"; do
      basename="${worker_s3_agent_config_paths[$key]##*/}"
      in_container_path="/var/run/secrets/worker-s3-agent-configs/${basename}"
      res+=( "${key}=${in_container_path}" )
    done
    IFS=','
    echo "${res[*]}"
  )

  ingress_class_name='haproxy'
  ingress_custom_annotations='haproxy.org/ssl-passthrough=true,route.openshift.io/termination=passthrough'
  ingress_controller_address="$( kubectl -n=haproxy-ingress get svc haproxy-ingress --template='{{ .spec.clusterIP }}' ):9142"

  e2e_command_args=(
    "--skip=${SO_SKIPPED_TESTS}"
    "--kubeconfig=/var/run/secrets/kubeconfig"
    "--loglevel=2"
    "--color=false"
    "--artifacts-dir=/tmp/artifacts"
    "--operator-namespace=${SO_OPERATOR_NAMESPACE}"
    "--scylladb-manager-namespace=${SO_SCYLLADB_MANAGER_NAMESPACE}"
    "--parallelism=${SO_E2E_PARALLELISM}"
    "--timeout=${SO_E2E_TIMEOUT}"
    "--feature-gates=${SCYLLA_OPERATOR_FEATURE_GATES}"
    "--node-tuning-namespace=${SO_NODE_TUNING_NAMESPACE}"
    "--ingress-controller-address=${ingress_controller_address}"
    "--ingress-controller-ingress-class-name=${ingress_class_name}"
    "--ingress-controller-custom-annotations=${ingress_custom_annotations}"
    "--scyllacluster-node-service-type=${SO_SCYLLACLUSTER_NODE_SERVICE_TYPE}"
    "--scyllacluster-nodes-broadcast-address-type=${SO_SCYLLACLUSTER_NODES_BROADCAST_ADDRESS_TYPE}"
    "--scyllacluster-clients-broadcast-address-type=${SO_SCYLLACLUSTER_CLIENTS_BROADCAST_ADDRESS_TYPE}"
    "--scyllacluster-storageclass-name=${SO_SCYLLACLUSTER_STORAGECLASS_NAME}"
    "--scyllacluster-reactor-backend=${SO_SCYLLACLUSTER_REACTOR_BACKEND:-}"
    "--scyllacluster-enable-parallel-node-operations=${SO_SCYLLACLUSTER_ENABLE_PARALLEL_NODE_OPERATIONS:-}"
    "--object-storage-bucket=${SO_BUCKET_NAME}"
    "--gcs-service-account-key-path=${gcs_sa_in_container_path}"
    "--s3-credentials-file-path=${s3_credentials_in_container_path}"
    "--s3-agent-config-path=${agent_config_in_container_path}"
  )

  if [[ -n "${private_registry_docker_config_in_container_path}" ]]; then
    e2e_command_args+=( "--private-registry-docker-config-path=${private_registry_docker_config_in_container_path}" )
  fi

  if [[ -n "${worker_kubeconfigs_in_container_paths}" ]]; then
    e2e_command_args+=( "--worker-kubeconfigs=${worker_kubeconfigs_in_container_paths}" )
  fi

  if [[ -n "${worker_gcs_sa_in_container_paths}" ]]; then
    e2e_command_args+=( "--worker-gcs-service-account-key-paths=${worker_gcs_sa_in_container_paths}" )
  fi

  if [[ -n "${worker_s3_credentials_in_container_paths}" ]]; then
    e2e_command_args+=( "--worker-s3-credentials-file-paths=${worker_s3_credentials_in_container_paths}" )
  fi

  if [[ -n "${worker_s3_agent_configs_in_container_paths}" ]]; then
    e2e_command_args+=( "--worker-s3-agent-config-paths=${worker_s3_agent_configs_in_container_paths}" )
  fi

  if [[ -n "${worker_object_storage_buckets_arg}" ]]; then
    e2e_command_args+=( "--worker-object-storage-buckets=${worker_object_storage_buckets_arg}" )
  fi

  if [[ -n "${SO_FOCUS+x}" ]]; then
    e2e_command_args+=( "--focus=${SO_FOCUS}" )
  fi

  if [[ -n "${SCYLLADB_IMAGE_REF}" ]]; then
    e2e_command_args+=( "--scylladb-image-ref=${SCYLLADB_IMAGE_REF}" )
  fi

  if [[ -n "${SCYLLADB_MANAGER_AGENT_IMAGE_REF}" ]]; then
    e2e_command_args+=( "--scylladb-manager-agent-image-ref=${SCYLLADB_MANAGER_AGENT_IMAGE_REF}" )
  fi

  if [[ -n "${SCYLLADB_UPDATE_FROM_IMAGE_REF}" ]]; then
    e2e_command_args+=( "--scylladb-update-from-image-ref=${SCYLLADB_UPDATE_FROM_IMAGE_REF}" )
  fi

  if [[ -n "${SCYLLADB_UPGRADE_FROM_IMAGE_REF}" ]]; then
    e2e_command_args+=( "--scylladb-upgrade-from-image-ref=${SCYLLADB_UPGRADE_FROM_IMAGE_REF}" )
  fi

  # Wait until SA is created - eliminates an existing race condition; there is a potential further race if
  # RBAC is not yet propagated to k8s API servers - in which case more hardening is due.
  kubectl -n=e2e wait --for=jsonpath='{.metadata.name}'=default serviceaccount/default --timeout=60s

  kubectl_create -n=e2e -f=- <<EOF
apiVersion: v1
kind: Pod
metadata:
  labels:
    app: e2e
  name: e2e
spec:
  restartPolicy: Never
  containers:
  - name: wait-for-artifacts
    command:
    - /usr/bin/sleep
    - infinity
    image: "${SO_IMAGE}"
    imagePullPolicy: Always
    volumeMounts:
    - name: artifacts
      mountPath: /tmp/artifacts
  - name: e2e
    command:
    - scylla-operator-tests
    - run
    - "${SO_SUITE}"
$(printf '    - "%s"\n' "${e2e_command_args[@]}")
    image: "${SO_IMAGE}"
    imagePullPolicy: Always
    volumeMounts:
    - name: artifacts
      mountPath: /tmp/artifacts
    - name: gcs-service-account-credentials
      mountPath: /var/run/secrets/gcs-service-account-credentials
    - name: s3-credentials
      mountPath: /var/run/secrets/s3-credentials
    - name: agent-config
      mountPath: /var/run/secrets/agent-config
    - name: private-registry
      mountPath: /var/run/secrets/private-registry
      readOnly: true
    - name: kubeconfig
      mountPath: /var/run/secrets/kubeconfig
      subPath: kubeconfig
      readOnly: true
    - name: worker-kubeconfigs
      mountPath: /var/run/secrets/worker-kubeconfigs
      readOnly: true
    - name: worker-gcs-service-account-credentials
      mountPath: /var/run/secrets/worker-gcs-service-account-credentials
      readOnly: true
    - name: worker-s3-credentials
      mountPath: /var/run/secrets/worker-s3-credentials
      readOnly: true
    - name: worker-s3-agent-configs
      mountPath: /var/run/secrets/worker-s3-agent-configs
      readOnly: true
  volumes:
  - name: artifacts
    emptyDir: {}
  - name: gcs-service-account-credentials
    secret:
      secretName: gcs-service-account-credentials
  - name: s3-credentials
    secret:
      secretName: s3-credentials
  - name: agent-config
    secret:
      secretName: agent-config
  - name: private-registry
    secret:
      secretName: private-registry
  - name: kubeconfig
    secret:
      secretName: kubeconfig
      items:
      - key: kubeconfig
        path: kubeconfig
  - name: worker-kubeconfigs
    secret:
      secretName: worker-kubeconfigs
  - name : worker-gcs-service-account-credentials
    secret:
      secretName: worker-gcs-service-account-credentials
  - name: worker-s3-credentials
    secret:
      secretName: worker-s3-credentials
  - name: worker-s3-agent-configs
    secret:
      secretName: worker-s3-agent-configs
EOF
  kubectl -n=e2e wait --for=condition=Ready pod/e2e

  exit_code="$( wait-for-container-exit-with-logs e2e e2e e2e )"

  kubectl_cp -n=e2e e2e:/tmp/artifacts -c=wait-for-artifacts "${ARTIFACTS}"

  ls -l "${ARTIFACTS}"

  kubectl -n=e2e delete pod/e2e --now --wait="${SO_WAIT_FOR_E2E_POD_DELETE}" || true

  if [[ "${exit_code}" != "0" ]]; then
    echo "E2E tests failed"
    exit "${exit_code}"
  fi

  wait
  echo "E2E tests finished successfully"
}
