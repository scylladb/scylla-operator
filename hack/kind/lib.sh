#!/bin/bash
#
# Copyright (C) 2026 ScyllaDB

# Helper functions for KIND-based E2E testing

shopt -s inherit_errexit

# Local registry backing KIND clusters. Set up by hack/kind/cluster-setup.sh and shared with the build helpers below.
KIND_REGISTRY_NAME="kind-registry"
KIND_REGISTRY_PORT="${KIND_REGISTRY_PORT:-5001}"
KIND_REGISTRY_HOST="localhost"

# find-node-tuning-namespace prints the node tuning namespace of the ScyllaDB Operator installed in the given namespace
# of the cluster KUBECONFIG points at, or nothing if the operator isn't installed there.
# $1 - namespace of ScyllaDB Operator, nothing if it isn't known
function find-node-tuning-namespace {
  local operator_namespace="${1:-}"
  if [[ -z "${operator_namespace}" ]]; then
    return 0
  fi

  local deployment
  if ! deployment="$( kubectl -n="${operator_namespace}" get deployment/scylla-operator -o=json --ignore-not-found )"; then
    return 1
  fi
  if [[ -z "${deployment}" ]]; then
    return 0
  fi

  # The flag takes precedence over the environment variable, and its last occurrence wins.
  jq -r '
    .spec.template.spec.containers[] | select(.name == "scylla-operator") |
    (.args // []) as $args |
    [
      ([range(0; $args | length) as $i |
        if ($args[$i] | startswith("--node-tuning-namespace=")) then ($args[$i] | ltrimstr("--node-tuning-namespace="))
        elif $args[$i] == "--node-tuning-namespace" then $args[$i + 1]
        else empty end
      ] | last),
      (.env // [] | map(select(.name == "SCYLLA_OPERATOR_NODE_TUNING_NAMESPACE") | .value) | last),
      "scylla-operator-node-tuning"
    ] | map(select(. != null)) | first
  ' <<< "${deployment}"
}

# start-kind-node-dbus installs and starts the system D-Bus daemon on every node of the KinD cluster.
# The node setup DaemonSet of a NodeConfig talks to the node's systemd over the system bus, which the kindest/node
# image doesn't ship. Nodes that already run it are left as they are.
# Usage: start-kind-node-dbus <cluster_name>
function start-kind-node-dbus {
  local cluster_name="${1:?Missing cluster name}"

  local nodes
  nodes="$( kind get nodes --name="${cluster_name}" )"

  local pids=()
  local node
  for node in ${nodes}; do
    podman exec "${node}" bash -euEo pipefail -O inherit_errexit -c '
if ! command -v dbus-daemon >/dev/null; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get -o Acquire::Retries=5 update -qq
  apt-get -o Acquire::Retries=5 install -y -qq --no-install-recommends dbus >/dev/null
fi
systemctl start dbus.service
' &
    pids+=( "$!" )
  done

  local pid
  for pid in "${pids[@]}"; do
    wait "${pid}"
  done
}

# build-and-push-operator-image builds the operator image and pushes it to the local registry, storing (and exporting)
# the reference in the variable named by $2. If that variable already names an image, the image is copied to the local
# registry instead of built. The Helm install composes the operator image as
# "<repository>/scylla-operator:<tag>", which an image elsewhere, e.g. one built by CI, may not fit. Only the image for
# the host's platform is copied.
# The image is pushed with tag $3 (defaults to "latest").
# Usage: build-and-push-operator-image <root_dir> <image_var_name> [<tag>]
function build-and-push-operator-image {
  local root_dir="${1:?Missing root dir}"
  local -n image_ref="${2:?Missing image variable name}"
  local tag="${3:-latest}"

  local tag_ref="${KIND_REGISTRY_HOST}:${KIND_REGISTRY_PORT}/scylladb/scylla-operator:${tag}"

  if [[ -n "${image_ref:-}" ]]; then
    echo "Copying operator image ${image_ref} to ${tag_ref}"
    # The local registry is served without TLS.
    local tls_verify="true"
    if [[ "${image_ref}" == "${KIND_REGISTRY_HOST}:${KIND_REGISTRY_PORT}/"* ]]; then
      tls_verify="false"
    fi
    podman pull --tls-verify="${tls_verify}" "${image_ref}"
    podman tag "${image_ref}" "${tag_ref}"
  else
    echo "Building operator image: ${tag_ref}"
    podman build --format docker -t "${tag_ref}" -f "${root_dir}/Dockerfile" "${root_dir}"
  fi

  # Push the image to the local registry. Use --tls-verify=false as we're running local registry without TLS.
  echo "Pushing operator image to local registry: ${tag_ref}"
  local digestfile
  digestfile="$( mktemp )"
  podman push --tls-verify=false --digestfile="${digestfile}" "${tag_ref}"

  # Deploy by digest: the ref changes with image content, so the kubelet's IfNotPresent cache never serves
  # a stale image on a reused cluster, while unchanged images stay cached (no pull-policy changes needed).
  image_ref="${KIND_REGISTRY_HOST}:${KIND_REGISTRY_PORT}/scylladb/scylla-operator@$( cat "${digestfile}" )"
  rm -f "${digestfile}"
  export "${2}"
  echo "Operator image reference: ${image_ref}"
}

# Private registry backing KIND clusters, for the jobs that install the operator and everything it runs from a registry
# that requires credentials (SO_KIND_PRIVATE_REGISTRY=true). The nodes get no credentials for it, so a Pod can only
# pull from it with the pull secrets it's given. The credentials are for testing only; the htpasswd file is generated
# from them with `htpasswd -Bbn`.
KIND_PRIVATE_REGISTRY_NAME="kind-private-registry"
KIND_PRIVATE_REGISTRY_PORT="${KIND_PRIVATE_REGISTRY_PORT:-5002}"
KIND_PRIVATE_REGISTRY_HOST="localhost"
KIND_PRIVATE_REGISTRY_USERNAME="scylla-operator-e2e"
KIND_PRIVATE_REGISTRY_PASSWORD="scylla-operator-e2e"

# start-kind-private-registry starts the private registry, unless it's already running, and connects it to the KIND
# network. The containerd configuration making the nodes reach it has to be in place before the cluster is created.
# Usage: start-kind-private-registry <root_dir>
function start-kind-private-registry {
  local root_dir="${1:?Missing root dir}"

  if [ "$( podman inspect -f '{{.State.Running}}' "${KIND_PRIVATE_REGISTRY_NAME}" 2>/dev/null || true )" != 'true' ]; then
    podman run \
      -d --restart=always -p "127.0.0.1:${KIND_PRIVATE_REGISTRY_PORT}:5000" --replace --network bridge --name "${KIND_PRIVATE_REGISTRY_NAME}" \
      --security-opt=label=disable \
      -v "$( realpath "${root_dir}/hack/kind/private-registry/htpasswd" ):/auth/htpasswd:ro" \
      -e REGISTRY_AUTH=htpasswd \
      -e REGISTRY_AUTH_HTPASSWD_REALM=kind-private-registry \
      -e REGISTRY_AUTH_HTPASSWD_PATH=/auth/htpasswd \
      registry:2
  fi

  if [ "$( podman inspect -f='{{json .NetworkSettings.Networks.kind}}' "${KIND_PRIVATE_REGISTRY_NAME}" )" = 'null' ]; then
    podman network connect "kind" "${KIND_PRIVATE_REGISTRY_NAME}"
  fi
}

# write-kind-private-registry-docker-config writes a Docker config JSON file with the credentials for the private
# registry.
# Usage: write-kind-private-registry-docker-config <path>
function write-kind-private-registry-docker-config {
  local path="${1:?Missing path}"

  local auth
  auth="$( printf '%s:%s' "${KIND_PRIVATE_REGISTRY_USERNAME}" "${KIND_PRIVATE_REGISTRY_PASSWORD}" | base64 -w0 )"
  printf '{"auths":{"%s:%s":{"auth":"%s"}}}\n' "${KIND_PRIVATE_REGISTRY_HOST}" "${KIND_PRIVATE_REGISTRY_PORT}" "${auth}" > "${path}"
}

# push-image-to-kind-private-registry copies an image to the private registry, keeping its repository path and tag,
# and stores (and exports) the reference of the copy in the variable named by $2. Only the image for the host's
# platform is copied, so the reference is pinned by the digest of the copy. The ScyllaDB version is read from the tag,
# so the copy keeps one: "latest" if the image ref has none.
# Usage: push-image-to-kind-private-registry <image_ref> <image_var_name>
# $1 - image ref with a tag, a digest or both, e.g. docker.io/scylladb/scylla:2026.1.0@sha256:...
function push-image-to-kind-private-registry {
  local source_ref="${1:?Missing image ref}"
  local -n image_ref="${2:?Missing image variable name}"

  if [[ ! "${source_ref}" =~ ^([^/]+)/([^:@]+)(:([^@]+))?(@sha256:[0-9a-f]{64})?$ ]] || [[ -z "${BASH_REMATCH[3]}${BASH_REMATCH[5]}" ]]; then
    echo "Invalid image ref '${source_ref}', expected <registry>/<repository>[:<tag>][@sha256:<digest>] with a tag or a digest" > /dev/stderr
    exit 1
  fi
  local source_registry="${BASH_REMATCH[1]}"
  local repository="${BASH_REMATCH[2]}"
  local tag="${BASH_REMATCH[4]:-latest}"
  local digest="${BASH_REMATCH[5]}"

  # Pull by the digest when there is one, as a reference can't have both.
  local pull_ref="${source_registry}/${repository}:${tag}"
  if [[ -n "${digest}" ]]; then
    pull_ref="${source_registry}/${repository}${digest}"
  fi

  local tag_ref="${KIND_PRIVATE_REGISTRY_HOST}:${KIND_PRIVATE_REGISTRY_PORT}/${repository}:${tag}"
  # The anonymous local registry is served without TLS too.
  local tls_verify="true"
  if [[ "${source_registry}" == "${KIND_REGISTRY_HOST}:${KIND_REGISTRY_PORT}" ]]; then
    tls_verify="false"
  fi
  podman pull --tls-verify="${tls_verify}" "${pull_ref}"
  podman tag "${pull_ref}" "${tag_ref}"

  local digestfile
  digestfile="$( mktemp )"
  # Signed images, like the UBI one, can't be pushed with their signatures, because the push recompresses the layers.
  # Nothing verifies signatures of the copies.
  podman push --tls-verify=false --remove-signatures --creds="${KIND_PRIVATE_REGISTRY_USERNAME}:${KIND_PRIVATE_REGISTRY_PASSWORD}" --digestfile="${digestfile}" "${tag_ref}"

  image_ref="${tag_ref}@$( cat "${digestfile}" )"
  rm -f "${digestfile}"
  export "${2}"
  echo "Private registry image reference: ${image_ref}"
}

# push-images-to-kind-private-registry copies the images of the operator and of the workloads the private registry
# jobs run to the private registry, and points the variables the install and the tests read them from at the copies.
# The images are the defaults, unless the variables already name others.
# Usage: push-images-to-kind-private-registry <root_dir> <operator_image_ref> <operator_image_var_name>
function push-images-to-kind-private-registry {
  local root_dir="${1:?Missing root dir}"
  local source_operator_image_ref="${2:?Missing operator image ref}"
  local project_config_file="${root_dir}/assets/config/config.yaml"

  push-image-to-kind-private-registry "${source_operator_image_ref}" "${3:?Missing operator image variable name}"

  push-image-to-kind-private-registry \
    "${SCYLLADB_IMAGE_REF:-docker.io/scylladb/scylla:$( yq -e '.operator.scyllaDBVersion' "${project_config_file}" )}" \
    SCYLLADB_IMAGE_REF
  push-image-to-kind-private-registry \
    "${SCYLLADB_MANAGER_IMAGE_REF:-docker.io/scylladb/scylla-manager:$( yq -e '.operator.scyllaDBManagerVersion' "${project_config_file}" )}" \
    SCYLLADB_MANAGER_IMAGE_REF
  push-image-to-kind-private-registry \
    "${SCYLLADB_MANAGER_AGENT_IMAGE_REF:-docker.io/scylladb/scylla-manager-agent:$( yq -e '.operator.scyllaDBManagerAgentVersion' "${project_config_file}" )}" \
    SCYLLADB_MANAGER_AGENT_IMAGE_REF
  push-image-to-kind-private-registry \
    "${SCYLLADB_NODE_EXPORTER_IMAGE_REF:-$( yq -e '.operator.scyllaDBNodeExporterImage' "${project_config_file}" )}" \
    SCYLLADB_NODE_EXPORTER_IMAGE_REF
  push-image-to-kind-private-registry \
    "${GRAFANA_IMAGE_REF:-$( yq -e '.operator.grafanaImage' "${project_config_file}" )}" \
    GRAFANA_IMAGE_REF
  push-image-to-kind-private-registry \
    "${BASH_TOOLS_IMAGE_REF:-$( yq -e '.operator.bashToolsImage' "${project_config_file}" )}" \
    BASH_TOOLS_IMAGE_REF
  # The config reloader runs in the Prometheus Pods, so it's taken from the prometheus-operator manifest the jobs
  # install.
  push-image-to-kind-private-registry \
    "${PROMETHEUS_CONFIG_RELOADER_IMAGE_REF:-$( yq -e 'select(.kind == "Deployment" and .metadata.name == "prometheus-operator") | .spec.template.spec.containers[] | select(.name == "prometheus-operator") | .args[] | select(test("^--prometheus-config-reloader=")) | sub("^--prometheus-config-reloader="; "")' "${root_dir}/examples/third-party/prometheus-operator.yaml" )}" \
    PROMETHEUS_CONFIG_RELOADER_IMAGE_REF

  # prometheus-operator runs Prometheus from the default base image tagged with the version, so the copy is referenced
  # by its repository alone.
  local prometheus_image_ref
  push-image-to-kind-private-registry \
    "quay.io/prometheus/prometheus:$( yq -e '.operator.prometheusVersion' "${project_config_file}" )" \
    prometheus_image_ref
  PROMETHEUS_DEFAULT_BASE_IMAGE="${prometheus_image_ref%@*}"
  PROMETHEUS_DEFAULT_BASE_IMAGE="${PROMETHEUS_DEFAULT_BASE_IMAGE%:*}"
  export PROMETHEUS_DEFAULT_BASE_IMAGE
  echo "Prometheus default base image: ${PROMETHEUS_DEFAULT_BASE_IMAGE}"
}

# find-deployment-namespace prints the namespace of the Deployment with the given name in the cluster KUBECONFIG points
# at, or nothing if there's none. It fails if there's such a Deployment in more than one namespace.
# $1 - Deployment name
function find-deployment-namespace {
  if [[ "$#" -ne 1 ]]; then
    echo -e "Missing arguments.\nUsage: ${FUNCNAME[0]} <deployment_name>" > /dev/stderr
    exit 1
  fi

  local namespaces
  namespaces="$( kubectl get deployments --all-namespaces --field-selector="metadata.name=${1}" -o=jsonpath='{range .items[*]}{.metadata.namespace}{"\n"}{end}' )"
  if [[ "$( wc -l <<< "${namespaces}" )" -gt 1 ]]; then
    echo "Deployment ${1} runs in more than one namespace: ${namespaces//$'\n'/, }" > /dev/stderr
    exit 1
  fi
  echo "${namespaces}"
}

# find-operator-namespace prints the namespace of the ScyllaDB Operator Deployment in the cluster KUBECONFIG
# points at, or nothing if the operator isn't installed. It fails if the operator runs in more than one namespace.
function find-operator-namespace {
  find-deployment-namespace scylla-operator
}

# find-scylladb-manager-namespace prints the namespace of the ScyllaDB Manager Deployment in the cluster KUBECONFIG
# points at, or nothing if ScyllaDB Manager isn't installed. It fails if ScyllaDB Manager runs in more than one
# namespace.
function find-scylladb-manager-namespace {
  find-deployment-namespace scylla-manager
}
