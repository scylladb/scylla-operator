# Security

This page explains the security model of ScyllaDB Operator: how TLS certificates are managed, how ScyllaDB authentication and authorization work on Kubernetes, how RBAC is structured, and how ScyllaDB Manager Agent communicates securely.

## TLS certificates

ScyllaDB Operator manages TLS certificates at two levels: for the **operator infrastructure** (webhook server) and for **ScyllaDB clusters** (client-to-node encryption, Alternator).

### Operator webhook TLS

The operator's webhook server requires a TLS certificate so that the Kubernetes API server can securely call it. This certificate is provisioned by [cert-manager](https://cert-manager.io/):

1. A **self-signed Issuer** (`scylla-operator-selfsigned-issuer`) is created in the operator's namespace, `scylla-operator` by default.
2. A **Certificate** (`scylla-operator-serving-cert`) is issued for the DNS name `scylla-operator-webhook.<namespace>.svc`, stored in a Secret of the same name.
3. The `ValidatingWebhookConfiguration` and `MutatingWebhookConfiguration` have the annotation `cert-manager.io/inject-ca-from: <namespace>/scylla-operator-serving-cert`, which tells cert-manager to inject the CA bundle into the webhook configurations so the Kubernetes API server trusts the webhook's certificate.

cert-manager is a hard dependency of the operator unless it is deployed via OLM on OpenShift, which handles webhook certificate provisioning natively.

### ScyllaDB cluster TLS

When the `AutomaticTLSCertificates` feature gate is enabled (default since v1.11, beta), the operator provisions a full PKI for each ScyllaDB cluster **without** requiring cert-manager. The operator manages certificates directly using its own internal certificate manager.

For each ScyllaDB datacenter (that is, each `ScyllaCluster` resource) the operator creates:

```{list-table}
:header-rows: 1

* - Resource
  - Type
  - Purpose
* - `<name>-local-client-ca`
  - Secret + ConfigMap
  - Client certificate authority — signs client certificates used for mutual TLS authentication to CQL. The CA bundle ConfigMap is distributed to ScyllaDB nodes as a truststore.
* - `<name>-local-user-admin`
  - Secret
  - Client certificate for the `admin` user — used for mTLS authentication to CQL.
* - `<name>-local-serving-ca`
  - Secret + ConfigMap
  - Serving certificate authority — signs the server certificate used by ScyllaDB for encrypted CQL connections.
* - `<name>-local-serving-certs`
  - Secret
  - Server certificate for ScyllaDB — contains a multi-SAN certificate covering all pod IPs, Service ClusterIPs, LoadBalancer addresses, internal DNS names, and `cql.<domain>` / `<hostID>.cql.<domain>` DNS names for each configured DNS domain.
* - `<name>-local-cql-connection-configs-admin`
  - Secret
  - Pre-built CQL connection configuration file containing the admin client certificate, key, and serving CA bundle for each DNS domain.
```

The operator watches all member Services and pod IPs and regenerates the serving certificate whenever the set of addresses changes (new pods, LoadBalancer address assignment, etc.).

#### How TLS is configured in ScyllaDB

When `AutomaticTLSCertificates` is enabled, the operator renders a managed `scylla.yaml` configuration that enables:

- **Client-to-node encryption** (`client_encryption_options`): enabled with `require_client_auth: true`, using the serving certificate and client CA truststore. CQL clients must present a valid client certificate signed by the cluster's client CA.
- **Encrypted CQL ports**: port `9142` (CQL over TLS) and port `19142` (shard-aware CQL over TLS) are configured alongside the unencrypted ports.

:::{note}
The operator does not configure inter-node encryption (`server_encryption_options`). Only client-to-node encryption is managed automatically.
:::

#### User-managed certificates

The `OperatorManaged` / `UserManaged` certificate toggle described below under [Alternator TLS](#alternator-tls) applies only to Alternator's serving certificate (`spec.alternator.servingCertificate`). CQL certificates are always operator-managed when `AutomaticTLSCertificates` is enabled.

### Alternator TLS

When Alternator is enabled (`spec.alternator` in `ScyllaCluster`), the operator creates a separate serving CA and certificate:

```{list-table}
:header-rows: 1

* - Resource
  - Purpose
* - `<name>-alternator-local-serving-ca`
  - CA for Alternator serving certificates.
* - `<name>-alternator-local-serving-certs`
  - Server certificate for the Alternator HTTPS endpoint (port 8043).
```

The Alternator serving certificate is configured through `spec.alternator.servingCertificate`, which supports two modes:

- **`OperatorManaged`** (default): the operator provisions and rotates the Alternator serving certificate automatically. You can specify `additionalDNSNames` and `additionalIPAddresses` in `operatorManagedOptions` to include custom SANs.
- **`UserManaged`**: you provide your own TLS certificate in a `kubernetes.io/tls` Secret referenced by `userManagedOptions.secretName`. The operator mounts this Secret but does not manage its lifecycle — you are responsible for rotation.

### Certificate rotation

The operator stores each CA's certificate and private key in a Secret, and the CA bundle that clients and ScyllaDB trust in a ConfigMap of the same name, under the `ca-bundle.crt` key.
For example, the serving CA of a `ScyllaCluster` is in the `<name>-local-serving-ca` Secret, and its bundle in the `<name>-local-serving-ca` ConfigMap.

#### When certificates are reissued

The operator reissues the certificates it manages before they expire:

```{list-table}
:header-rows: 1

* - Certificates
  - Validity
  - Reissued after
* - CAs (`<name>-local-serving-ca`, `<name>-local-client-ca`, `<name>-alternator-local-serving-ca`)
  - 10 years
  - 8 years
* - Serving certificates (`<name>-local-serving-certs`, `<name>-alternator-local-serving-certs`)
  - 30 days
  - 20 days
* - Admin client certificate (`<name>-local-user-admin`)
  - 10 years
  - 8 years
```

Serving certificates are also reissued whenever the addresses or DNS names they cover change, for example when you add or remove nodes, when a ScyllaDB Pod gets a new IP address, or when you change `dnsDomains`.
Clients that use the current serving CA bundle aren't affected.

A CA is also reissued before its time in these situations:

- You change the operator's `--crypto-key-type` flag. The operator reissues the CAs of all the clusters it manages.
- You delete a CA Secret.
- You delete and recreate a `ScyllaCluster`, for example when recovering from a disaster. Its CA Secrets and CA bundle ConfigMaps are deleted with it, so the recreated cluster gets new CAs, and its CA bundles don't contain the previous ones. Clients need the new serving CA bundle and new client certificates.

#### What a CA reissue means for clients

A reissued CA has a new key, and all the certificates it signs are reissued right away.
The operator adds the new CA to the CA bundle and keeps the previous CAs in it until they expire. As a result:

- ScyllaDB keeps accepting client certificates signed by a previous client CA, because it trusts the whole client CA bundle.
- ScyllaDB starts serving a certificate signed by the new serving CA right away. Clients that verify ScyllaDB against a copy of the serving CA bundle taken before the reissue reject it until they get the current bundle.

To keep clients working across a CA reissue:

- In Kubernetes, mount the serving CA bundle ConfigMap into your application Pods instead of copying it, as described in [Mount TLS files in application Pods](../connect-your-app/connect-via-cql.md#mount-tls-files-in-application-pods).
- Outside Kubernetes, extract the serving CA bundle again after the reissue. The same applies to the `<name>-local-cql-connection-configs-admin` Secret, which embeds the serving CA bundle.

## Authentication and authorization

### CQL authentication

ScyllaDB authentication and authorization are **not** enabled by the operator by default. To enable them, provide a ConfigMap with a custom `scylla.yaml` that sets:

```yaml
authenticator: PasswordAuthenticator
authorizer: CassandraAuthorizer
```

This ConfigMap is referenced in the `ScyllaCluster` spec and is merged with the operator-managed configuration.

When `AutomaticTLSCertificates` is enabled, CQL connections also require mutual TLS (client certificate authentication). This provides two layers of authentication: TLS client certificates at the transport level and username/password at the CQL protocol level.

When authentication is enabled, give ScyllaDB Manager a CQL login and a client certificate through `.spec.scyllaDBManager.cql`. See [CQL credentials and client certificate](manager.md#cql-credentials-and-client-certificate).

Starting with ScyllaDB 2026.2, the default `cassandra`/`cassandra` superuser no [longer exists by default](https://github.com/scylladb/scylladb/pull/27215). It is recommended to create application-specific roles with minimal privileges.

### Alternator authorization

Alternator authorization is controlled by the `insecureDisableAuthorization` field in the Alternator spec:

- When authorization is **enabled** (the default for new clusters), Alternator requests must include valid AWS Signature Version 4 credentials. The credentials are derived from CQL roles — the `username` maps to the AWS access key, and the `salted_hash` of the password maps to the secret key.
- When `insecureDisableAuthorization` is set to `true`, any request is accepted without authentication. This is intended only for development and testing.

:::{caution}
For backwards compatibility, authorization is disabled when using a manual Alternator port (the deprecated `port` field) and `insecureDisableAuthorization` is not explicitly set. Always set `insecureDisableAuthorization: false` explicitly in production.
:::

## RBAC

The operator uses [Kubernetes RBAC](https://kubernetes.io/docs/reference/access-authn-authz/rbac/) to control access at three levels: operator permissions, ScyllaDB pod permissions, and user-facing roles.

### Operator ClusterRole

The `scylladb:controller:operator` ClusterRole is an [aggregated ClusterRole](https://kubernetes.io/docs/reference/access-authn-authz/rbac/#aggregated-clusterroles) that combines permissions from multiple component ClusterRoles selected by the label `rbac.operator.scylladb.com/aggregate-to-scylla-operator: "true"`. This includes permissions to manage pods, Services, StatefulSets, PVCs, Secrets, ConfigMaps, Jobs, PodDisruptionBudgets, ServiceMonitors, PrometheusRules, and all ScyllaDB CRDs.

The operator runs as the `scylla-operator` ServiceAccount in its namespace, bound to the aggregate ClusterRole via a ClusterRoleBinding.

On OpenShift, additional permissions are added through a separate component ClusterRole (e.g., SecurityContextConstraints access).

### Member ClusterRole

Each ScyllaDB pod runs with a dedicated ServiceAccount created for each ScyllaDB cluster (named `<cluster-name>-member`). This ServiceAccount is bound to the `scyllacluster-member` aggregate ClusterRole via a namespaced RoleBinding.

The member ClusterRole grants the sidecar running inside each ScyllaDB pod the minimum permissions it needs:

- **Read** pods, Secrets, ConfigMaps, Services, and StatefulSets — the sidecar reads its own identity, certificates, and cluster topology.
- **Write** pods and Services — the sidecar updates annotations on its own Service (host ID, token ring hash) and pod labels.
- **Read** internal node-status report resources — used for [bootstrap synchronisation](bootstrap-sync.md) state.

### User-facing ClusterRoles

The operator installs two ClusterRoles for Kubernetes users who manage ScyllaDB resources:

```{list-table}
:header-rows: 1

* - ClusterRole
  - Aggregated to
  - Permissions
* - `scyllacluster-view`
  - `admin`, `edit`, `view`
  - Read-only access to ScyllaDB CRDs (`ScyllaClusters`, `ScyllaDBMonitorings`, `ScyllaDBManagerClusterRegistrations`, `ScyllaDBManagerTasks`).
* - `scyllacluster-edit`
  - `admin`, `edit`
  - Create, update, patch, and delete ScyllaDB CRDs.
```

These ClusterRoles are aggregated into the default Kubernetes `admin`, `edit`, and `view` ClusterRoles. This means any user who has the Kubernetes `edit` role in a namespace can automatically create and manage ScyllaDB clusters in that namespace.

### Monitoring ClusterRoles

Additional aggregate ClusterRoles exist for monitoring components:

- **Prometheus** (`scylladb:monitoring:prometheus`): permissions to read endpoints, pods, Services, and nodes. Required for Prometheus service discovery.
- **Grafana** (`scylladb:monitoring:grafana`): permissions to manage Grafana-related ConfigMaps and Secrets.

## ScyllaDB Manager Agent security

ScyllaDB Manager communicates with ScyllaDB nodes through the [Manager Agent](manager.md), which runs as a sidecar container in each ScyllaDB pod. The Agent exposes a REST API on port 10001.

### Authentication token

The operator generates a unique authentication token for each `ScyllaCluster` and stores it in a Secret named `<cluster-name>-auth-token`. This token is:

- Mounted into the Agent sidecar container as a configuration file.
- Used by ScyllaDB Manager to authenticate API calls to the Agent.
- Used by the operator itself when it communicates with the Agent (for example, to coordinate cleanup jobs).

In multi-DC deployments using multiple `ScyllaCluster` resources, ScyllaDB Manager needs a single token to communicate with all datacenters. You must manually extract the token from one datacenter's `<cluster-name>-auth-token` Secret, patch it into the other datacenters' Secrets, and then rolling-restart those datacenters so the Agent picks up the new token.

### Shared namespace

ScyllaDB Manager is deployed in its own namespace, `scylla-manager` unless you [choose another one](manager.md#choose-the-scylladb-manager-namespace). It needs network access to the Agent API port (10001) on every ScyllaDB pod, regardless of namespace. The Manager does not require RBAC access to the Kubernetes API — it communicates directly with the Agents over HTTP using the authentication token.

:::{caution}
The Agent authentication token is a bearer token. Anyone with read access to the token Secret can impersonate ScyllaDB Manager and issue commands to the Agent (backups, repairs, host operations). Restrict Secret read access in the ScyllaDB namespace to trusted operators.
:::

## Admission webhooks

The operator runs a dedicated webhook server (separate Deployment from the operator controller) that serves two admission webhooks: a validating webhook that validates ScyllaDB CRDs upon creation or modification, and a mutating webhook that sets defaults on selected ScyllaDB CRDs upon creation.

Both webhooks are configured with `failurePolicy: Fail`, meaning that if the webhook server is unreachable, the Kubernetes API server rejects the request. This prevents invalid configurations from being applied when the webhook is down, but it also means the webhook server must be available for any ScyllaDB resource mutation.

## Network policies

The operator does **not** create Kubernetes NetworkPolicy resources automatically. You can create them manually so that their selectors match node labels defined in `ScyllaCluster`'s `.spec.podMetadata.labels`.

## Related pages

- [Understand](index.md) — reconciliation model and component layout.
- [Manager](manager.md) — ScyllaDB Manager deployment model.
- [Pod disruption budgets](pod-disruption-budgets.md) — how operator and webhook PDBs protect availability.
- [Sidecar](sidecar.md) — containers in a ScyllaDB pod, including the Agent sidecar.
- [Ignition](ignition.md) — startup gating that depends on certificate readiness.
