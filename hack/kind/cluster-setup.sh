#!/usr/bin/env bash

set -euEo pipefail
shopt -s inherit_errexit

# This script makes sure that a KinD cluster is set up with the operator and its dependencies deployed.
# If a cluster already exists, it will be reused unless the RECREATE environment variable is set to "true".
# It sets up a local container registry and connects it to the KinD cluster, builds and pushes the operator image
# (unless SO_IMAGE is already set), and deploys the full operator stack (cert-manager, prometheus-operator,
# haproxy-ingress, the operator, and scylla-manager).
# With SO_KIND_PRIVATE_REGISTRY set to "true", it also sets up a private registry that requires credentials and
# installs the operator and ScyllaDB Manager, with the images they run, from it.

readonly repo_root="$( dirname "${BASH_SOURCE[0]}" )/../.."

source "${repo_root}/hack/kind/lib.sh"
source "${repo_root}/hack/lib/assets.sh"

kind_node_image="$( get-config '.operatorTests.kindNodeImage' )"

# Ensure all kind calls use podman.
export KIND_EXPERIMENTAL_PROVIDER=podman

SO_KIND_PRIVATE_REGISTRY="${SO_KIND_PRIVATE_REGISTRY:-false}"

if [ -z "${CLUSTER_NAME}" ]; then
  echo "CLUSTER_NAME must be set" > /dev/stderr
  exit 1
fi

# If RECREATE is set to "true", delete any existing KinD cluster and Podman network.
if [ "${RECREATE:-false}" == "true" ]; then
    kind delete cluster --name="${CLUSTER_NAME}" || true
    podman network rm -f kind || true
fi

# Ensure there's a `kind` IPv4 network.
if ! podman network inspect kind >/dev/null 2>&1; then
  echo "Creating kind IPv4-only network..."
  podman network create kind
fi

# Generate containerd registry configuration (mounted into KinD nodes via cluster-config.yaml).
internal_reg_port=5000
containerd_reg_dir="${repo_root}/hack/kind/containerd-registries/localhost:${KIND_REGISTRY_PORT}"
mkdir -p "${containerd_reg_dir}"
cat > "${containerd_reg_dir}/hosts.toml" <<EOF
[host."http://${KIND_REGISTRY_NAME}:${internal_reg_port}"]
EOF

if [[ "${SO_KIND_PRIVATE_REGISTRY}" == "true" ]]; then
  # The nodes get no credentials for the private registry, only the address.
  private_containerd_reg_dir="${repo_root}/hack/kind/containerd-registries/localhost:${KIND_PRIVATE_REGISTRY_PORT}"
  mkdir -p "${private_containerd_reg_dir}"
  cat > "${private_containerd_reg_dir}/hosts.toml" <<EOF
[host."http://${KIND_PRIVATE_REGISTRY_NAME}:${internal_reg_port}"]
EOF
fi

# Ensure KinD cluster exists.
if ! kind get clusters | grep -q "^${CLUSTER_NAME}$"; then
    KIND_CREATE_CMD=(kind create cluster --name="${CLUSTER_NAME}" --config="${repo_root}/hack/kind/cluster-config.yaml" --image="${kind_node_image}" --retain)

    # As we rely on rootless Podman, we need to delegate cgroup management to the user systemd instance (this is implicitly
    # done on systems with systemd >= 252, but needs to be explicit on older systems).
    # See https://kind.sigs.k8s.io/docs/user/rootless/ for more details.

    # Check if systemd is the init system.
    if [ -d /run/systemd/system ] && command -v systemd-run >/dev/null 2>&1; then
        echo "Systemd detected. Delegating cgroups via systemd-run."
        systemd-run --scope --user -p "Delegate=yes" "${KIND_CREATE_CMD[@]}"
    else
        # Most likely in a container with no systemd (e.g., in CI).
        echo "No systemd detected. Running kind directly."
        "${KIND_CREATE_CMD[@]}"
    fi
else
    echo "Reusing existing KinD cluster: ${CLUSTER_NAME}"
fi

# NodeConfig's node setup needs the system D-Bus and xfsprogs on every node.
start-kind-node-dbus "${CLUSTER_NAME}"

# Loop devices are attached on the host's kernel and outlive the KinD cluster that attached them, so on a reused host
# detach the ones whose image went away with an earlier cluster.
podman exec "${CLUSTER_NAME}-control-plane" bash -euEo pipefail -c '
losetup --list --noheadings --output=NAME,BACK-FILE | while read -r name file; do
  case "${file}" in
    *persistent-volumes*.img" (deleted)")
      echo "Detaching stale loop device ${name} (${file})"
      losetup --detach "${name}"
      ;;
  esac
done
'

# Format the loop device images of hack/kind/nodeconfig.yaml up front, see the comment there.
loop_suffix="$( head -c 4 /dev/urandom | od -An -tx1 | tr -d ' \n' )"
for worker in worker worker2; do
  podman exec "${CLUSTER_NAME}-${worker}" bash -euEo pipefail -c "
image=/var/lib/so-e2e-${loop_suffix}-${worker}-persistent-volumes.img
if [[ ! -e \"\${image}\" ]]; then
  truncate -s 40G \"\${image}\"
  mkfs.xfs -q \"\${image}\"
fi
"
done

# Set up a local registry for the KinD cluster following https://kind.sigs.k8s.io/docs/user/local-registry/.
if [ "$(podman inspect -f '{{.State.Running}}' "${KIND_REGISTRY_NAME}" 2>/dev/null || true)" != 'true' ]; then
  podman run \
    -d --restart=always -p "127.0.0.1:${KIND_REGISTRY_PORT}:${internal_reg_port}" --replace --network bridge --name "${KIND_REGISTRY_NAME}" \
    registry:2
fi

# Connect registry to KinD network.
if [ "$(podman inspect -f='{{json .NetworkSettings.Networks.kind}}' "${KIND_REGISTRY_NAME}")" = 'null' ]; then
  podman network connect "kind" "${KIND_REGISTRY_NAME}"
fi

if [[ "${SO_KIND_PRIVATE_REGISTRY}" == "true" ]]; then
  start-kind-private-registry "${repo_root}"
fi

# Set up KUBECONFIG for kubectl commands during deployment.
KUBECONFIG="$(mktemp --suffix ".kubeconfig")"
kind get kubeconfig --name="${CLUSTER_NAME}" > "${KUBECONFIG}"
export KUBECONFIG
trap 'rm -f "${KUBECONFIG}"' EXIT

# Inform KinD cluster about the local registry.
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: ConfigMap
metadata:
  name: local-registry-hosting
  namespace: kube-public
data:
  localRegistryHosting.v1: |
    host: "${KIND_REGISTRY_HOST}:${KIND_REGISTRY_PORT}"
    help: "https://kind.sigs.k8s.io/docs/user/local-registry/"
EOF

REENTRANT="${REENTRANT:-true}"
export REENTRANT

# Use 'standard' storage class that comes with KinD by default.
# This must be set before sourcing run-e2e-shared.env.sh, which would otherwise default to 'scylladb-local-xfs'.
SO_SCYLLACLUSTER_STORAGECLASS_NAME="${SO_SCYLLACLUSTER_STORAGECLASS_NAME:-standard}"
export SO_SCYLLACLUSTER_STORAGECLASS_NAME

# The ScyllaDB nodes get an XFS filesystem on a loop device from a NodeConfig, served by the local CSI driver as the
# scylladb-local-xfs storage class.
SO_NODECONFIG_PATH="$( mktemp --suffix=.yaml )"
sed "s/LOOP_SUFFIX/${loop_suffix}/g" "${repo_root}/hack/kind/nodeconfig.yaml" > "${SO_NODECONFIG_PATH}"
export SO_NODECONFIG_PATH
SO_CSI_DRIVER_PATH="${SO_CSI_DRIVER_PATH-${repo_root}/examples/common/local-volume-provisioner/local-csi-driver/}"
export SO_CSI_DRIVER_PATH

source "${repo_root}/hack/.ci/run-e2e-shared.env.sh"

# Build and push operator image to the local registry (skips if SO_IMAGE is already set).
build-and-push-operator-image "${repo_root}" SO_IMAGE

# Set up ARTIFACTS directory to store manifests that are used to deploy the operator stack for inspection.
ARTIFACTS="${ARTIFACTS:-$( mktemp -d )}"
export ARTIFACTS

operator_image_ref="${SO_IMAGE}"
if [[ "${SO_KIND_PRIVATE_REGISTRY}" == "true" ]]; then
  push-images-to-kind-private-registry "${repo_root}" "${SO_IMAGE}" operator_image_ref

  SO_IMAGE_PULL_SECRET_DOCKER_CONFIG_PATH="$( mktemp --suffix ".json" )"
  export SO_IMAGE_PULL_SECRET_DOCKER_CONFIG_PATH
  trap 'rm -f "${KUBECONFIG}" "${SO_IMAGE_PULL_SECRET_DOCKER_CONFIG_PATH}"' EXIT
  write-kind-private-registry-docker-config "${SO_IMAGE_PULL_SECRET_DOCKER_CONFIG_PATH}"
fi

# Deploy the full operator stack (cert-manager, prometheus, haproxy-ingress, operator, scylla-manager).
"${repo_root}/hack/ci-deploy.sh" "${operator_image_ref}"

# Deploy MinIO as the object storage for backup/restore e2e tests.
minio_deploy_dir="${ARTIFACTS}/deploy/minio"
mkdir -p "${minio_deploy_dir}"
cp "${repo_root}"/hack/.ci/manifests/namespaces/minio/*.yaml "${minio_deploy_dir}"
yq e --inplace '.spec.storageClassName = env(SO_SCYLLACLUSTER_STORAGECLASS_NAME)' "${minio_deploy_dir}/10_pvc.yaml"

kubectl apply --server-side=true -f "${minio_deploy_dir}"
kubectl -n minio rollout status --timeout=5m deployment.apps/minio
