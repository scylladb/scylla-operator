---
name: verify-monitoring-bump
description: Verify that a scylla-monitoring bump (new dashboards and Prometheus rules, a new Grafana or Prometheus version) works under ScyllaDB Operator before it's merged. Use on Renovate's scylla-monitoring PRs, on any PR that moves the scylla-monitoring submodule, or when asked whether new dashboards work with the operator.
metadata:
  audience: maintainers
---

# Verify a scylla-monitoring bump

ScyllaDB Operator embeds scylla-monitoring's dashboards and Prometheus rules, but not its Prometheus scrape config or
its Grafana setup: the operator's ServiceMonitor, Grafana Deployment and `grafana.ini` take their place. A bump can
pass CI and still not work in the operator. CI's ScyllaDBMonitoring e2e runs a one-node cluster and, right after the
rollout, checks targets, rule health, the dashboard list, the home dashboard and the data source. It doesn't check
that the scraped series carry the labels the dashboards filter on, that dashboard variables resolve, or that Grafana
survives its first minutes.

You're the tester here. The checks below say what to find out and why; the commands are examples that worked for the
4.17 bump. The dashboard format, upstream's files, CI and the operator change over time, so adapt the commands, and
sanity-check what they return: a check that finds nothing is more likely broken than passing.

Misses that this skill exists for, to calibrate what "broken" looks like:
- scylla-monitoring 4.17 filters and groups by `rack`, which the ServiceMonitor didn't set: every per-rack view
  (the rack dropdown, grouping by Rack, the per-rack rows) was empty, while the default view looked fine.
- 4.17's decompressed dashboards outgrew the 50Mi `decompressed-configmaps` emptyDir: Grafana was evicted at start.
- Grafana 13.3 downloads plugins in the background and filled the 100Mi `grafana-storage` emptyDir within minutes:
  Grafana was evicted after the e2e had already passed.

The bump isn't ready to merge while a check fails or a finding is unexplained. Report and propose the operator change;
don't comment on the PR or push anything unless the user asks.

## Prepare

The commands use `upstream` for the scylladb/scylla-operator remote; check `git remote -v`.

```bash
PR=<number>
HEAD_REF="monitoring-bump-${PR}"
git fetch upstream master "pull/${PR}/head:${HEAD_REF}"
BASE_REF="$(git merge-base upstream/master "${HEAD_REF}")"
WORK="$(mktemp -d)"
mkdir -p "${WORK}/base" "${WORK}/head"
git archive "${BASE_REF}" assets | tar -x -C "${WORK}/base"
git archive "${HEAD_REF}" assets | tar -x -C "${WORK}/head"
```

## 1. The bump is complete

The submodule commit must move together with `.gitmodules`, and `make update` must have regenerated
`assets/monitoring` and `assets/config/config.yaml` (Renovate only changes `.gitmodules`; its PR body lists the manual
steps). `checks / verify` compares the assets with the submodule, and `checks / unit` covers the default dashboard
and `TestPrometheusOperatorCompatibility`.

```bash
git diff --stat "${BASE_REF}" "${HEAD_REF}" -- .gitmodules submodules assets/config | cat
```

## 2. What upstream changed in the parts the operator replaces

Read upstream's diff of its Prometheus scrape templates and its Grafana start script between the two versions, and
decide what the operator has to mirror: relabelings that add, derive or drop labels; Grafana environment variables,
feature toggles and plugin settings; newly scraped services. In 4.17, upstream stopped dropping `rack` from scraped
series, which is the change the operator missed.

```bash
OLD="$(git ls-tree "${BASE_REF}" submodules/github.com/scylladb/scylla-monitoring | awk '{print $3}')"
NEW="$(git ls-tree "${HEAD_REF}" submodules/github.com/scylladb/scylla-monitoring | awk '{print $3}')"
gh api "repos/scylladb/scylla-monitoring/compare/${OLD}...${NEW}" --jq '.files[]
  | select(.filename | test("^prometheus/prometheus.*template|^start-grafana.sh$|^versions.sh$"))
  | "=== \(.filename)\n\(.patch)"'
```

When the Grafana or Prometheus version changes (`grafanaImage` and `prometheusVersion` in `assets/config/config.yaml`),
read their release notes for provisioning, plugin installation, storage, configuration defaults, removed flags and
removed feature toggles. A Prometheus version prometheus-operator doesn't support yet fails
`TestPrometheusOperatorCompatibility`.

Check the rules with the new Prometheus's `promtool`. Upstream reuses record names with different labels, so leave
out the duplicate-rules lint:

```bash
PROMETHEUS_VERSION="$(yq '.operator.prometheusVersion' "${WORK}/head/assets/config/config.yaml")"
podman run --rm -v "${WORK}/head/assets/monitoring/prometheus/v1/rules:/rules:ro,Z" --entrypoint sh \
  "quay.io/prometheus/prometheus:${PROMETHEUS_VERSION}" -c 'promtool check rules --lint=none /rules/*.yml'
```

## 3. Labels the new dashboards and rules depend on

List the labels the head's dashboards and rules filter, group or template on that the base's didn't. Every one of
them has to be on the series the operator scrapes. The operator sets `cluster`, `dc` and `instance` (and the
labels in its metric relabelings) in `assets/monitoring/prometheus/v1/scylladb.servicemonitor.yaml`; prometheus-operator
adds `job`, `namespace`, `service`, `pod`, `container` and `endpoint`. Anything else has to come from ScyllaDB or
node_exporter themselves, which step 5 checks.

This reads every string in the dashboards, so it doesn't depend on Grafana's dashboard schema:

```bash
labels() {
  find "$1" -name '*.json' -exec jq -r '.. | strings' {} + \
    | grep -oE '[A-Za-z_][A-Za-z0-9_]* *(=~|!~|!=|=) *"|\b(by|without|on|ignoring|group_left|group_right) *\([^()]*\)|label_values\([^()]*\)|\{\{ *[A-Za-z_][A-Za-z0-9_]* *\}\}' \
    | sed -E 's/^(by|without|on|ignoring|group_left|group_right) *\(//; s/^label_values\(.*, *//; s/[{}()"=~!]//g' \
    | tr ',' '\n' | tr -d ' ' | grep -xE '[A-Za-z_][A-Za-z0-9_]*' | sort -u
}
D=assets/monitoring/grafana/v1alpha1/dashboards
comm -13 <(labels "${WORK}/base/${D}") <(labels "${WORK}/head/${D}")
```

For the 4.17 bump this printed `cpu event index_name ks_index operation rack reader`, and `rack` was the gap. Also
read the options of "group by" custom variables (in 4.17, `Rack : dc\,rack`) and grep the rules' `expr:` lines the
same way.

## 4. Size limits

The operator ships each dashboards folder as a gzipped ConfigMap, which can't exceed 1 MiB, and Grafana's init
container decompresses all of them into the `decompressed-configmaps` emptyDir. Compare the decompressed size with
the `sizeLimit` values in `assets/monitoring/grafana/v1alpha1/deployment.yaml`; leave room for the next versions,
since each ScyllaDB minor adds a folder:

```bash
du -sh --apparent-size "${WORK}/head/${D}/platform"
grep -B2 sizeLimit "${WORK}/head/assets/monitoring/grafana/v1alpha1/deployment.yaml"
```

`grafana-storage` usage only shows up live, in step 5.

## 5. Live

Run the PR's operator on a kind cluster of your own; never reuse a cluster someone else may be using.

1. Find the operator image CI built for the PR. Its tag is the run ID of the PR workflow:

   ```bash
   RUN="$(gh pr checks "${PR}" --json name,link --jq '.[] | select(.name == "image / manifest") | .link' \
     | sed -E 's|.*/runs/([0-9]+)/.*|\1|')"
   IMAGE="quay.io/scylladb-dev/ci:scylla-operator-${RUN}"
   skopeo inspect --raw "docker://${IMAGE}" >/dev/null && echo "${IMAGE}"
   ```

2. Deploy it from a checkout of the PR head, so the manifests match the image. The kind binary has to support
   `.operatorTests.kindNodeImage`. `kind create` switches the default kubeconfig's context, so use a kubeconfig of
   your own:

   ```bash
   git worktree add --detach "${WORK}/src" "${HEAD_REF}"
   make -C "${WORK}/src" kind-setup KIND_CLUSTER_NAME=monitoring-bump SO_IMAGE="${IMAGE}" \
     SO_DISABLE_SCYLLADB_MANAGER_DEPLOYMENT=true
   kind get kubeconfig --name monitoring-bump > "${WORK}/kubeconfig"
   export KUBECONFIG="${WORK}/kubeconfig"
   ```

3. Create a ScyllaCluster with three racks, so the per-rack views have something to show, and a ScyllaDBMonitoring.
   The operator renders the same ServiceMonitor and rules in the Managed and External Prometheus modes.

   ```bash
   SKILL=.claude/skills/verify-monitoring-bump
   CONFIG="${WORK}/head/assets/config/config.yaml"
   kubectl create namespace monitoring-bump
   yq ".spec.version = \"$(yq '.operator.scyllaDBVersion' "${CONFIG}")\" |
       .spec.agentVersion = \"$(yq '.operator.scyllaDBManagerAgentVersion' "${CONFIG}")\"" \
     "${SKILL}/manifests/scyllacluster.yaml" | kubectl -n monitoring-bump apply --server-side -f -
   kubectl -n monitoring-bump apply --server-side -f "${SKILL}/manifests/scylladbmonitoring.yaml"
   for o in scyllaclusters.scylla.scylladb.com/scylla scylladbmonitorings.scylla.scylladb.com/monitoring; do
     kubectl -n monitoring-bump wait --timeout=15m --for=condition=Progressing=False "${o}"
     kubectl -n monitoring-bump wait --timeout=15m --for=condition=Available=True "${o}"
   done
   kubectl -n monitoring-bump port-forward svc/monitoring-prometheus 19090:9090 &
   kubectl -n monitoring-bump port-forward svc/monitoring-grafana 13000:3000 &
   kubectl -n monitoring-bump get secret monitoring-grafana-admin-credentials -o json | jq '.data | map_values(@base64d)'
   ```

4. Check Prometheus. Both endpoints serve TLS with a self-signed certificate.

   - Every target is up and every rule group is loaded and healthy:

     ```bash
     curl -sk https://localhost:19090/api/v1/targets | jq -r '.data.activeTargets[] | "\(.labels.job) \(.health) \(.lastError)"'
     curl -sk https://localhost:19090/api/v1/rules | jq -r '.data.groups[] | "\(.name) \([.rules[] | .health] | group_by(.) | map("\(.[0])=\(length)"))"'
     ```

     Health `unknown` right after a reload, and duplicate-series errors for a few minutes after a relabeling change,
     clear up on their own. A missing group means prometheus-operator rejected a PrometheusRule: read its logs. A
     target that times out may be the host rather than the bump: compare with a master build.
   - Every label from step 3 is on the scraped series. Use instant queries: the label-values and series APIs keep
     returning series that went stale minutes ago.

     ```bash
     for l in rack cpu event; do
       echo "${l}: $(curl -sk --get https://localhost:19090/api/v1/query \
         --data-urlencode "query=count({__name__=~\".+\", ${l}!=\"\"})" | jq -r '.data.result[0].value[1] // 0')"
     done
     ```

     A missing label is a gap when the metrics it's used with are scraped. It's expected when they come from a
     feature this cluster doesn't run: Alternator, ScyllaDB Manager, vector search, secondary indexes, or labels
     ScyllaDB Cloud adds.

5. Look at Grafana at `https://localhost:13000`, as a user would. Start with the default dashboard
   (`grafanaDefaultPlatformDashboard`) and every dashboard or section the bump adds.
   - Every topology dropdown (cluster, dc, rack, node, shard) lists this cluster's values.
   - Grouping by each option of the "by" dropdown gives one series per value.
   - Sections and tabs with their own variables render them.
   - No panel shows an error.

   To check a variable without the browser, take its `label_values(<selector>, <label>)` query and run
   `count by (<label>) (<selector>)` as an instant query, with the variables replaced by `.*`. For a gap, take before
   and after screenshots for the report.

6. Let Grafana run for 10 minutes, then check that it hasn't restarted or been evicted and that its emptyDirs stay
   well under their limits:

   ```bash
   POD="$(kubectl -n monitoring-bump get pods -l scylla-operator.scylladb.com/deployment-name=monitoring-grafana -o name)"
   kubectl -n monitoring-bump get "${POD}" -o jsonpath='{range .status.containerStatuses[*]}{.name} restarts={.restartCount}{"\n"}{end}'
   kubectl -n monitoring-bump get events --field-selector reason=Evicted
   kubectl -n monitoring-bump exec "${POD}" -c grafana -- du -sh /var/lib/grafana /var/run/dashboards/scylladb
   kubectl -n monitoring-bump logs "${POD}" -c grafana | grep 'level=error' \
     | grep -oE 'logger=[^ ]+|msg="[^"]{0,80}' | paste - - | sort | uniq -c | sort -rn
   ```

   Grafana logs some errors on every start (with 13.3, `failed to update managedFields` once per dashboard). If an
   error message looks related to the bump and you can't tell whether it's new, compare with a build of the base.

7. If you found a gap, check the fix live: build the operator from a branch with the fix by running `kind-setup` with
   `SO_IMAGE` unset, and repeat the checks.

8. Clean up: stop the port-forwards, `kind delete cluster --name monitoring-bump`, and
   `git worktree remove --force "${WORK}/src"`.

## Report

Start with the verdict: ready to merge, or not and why. Then list what you checked and what you found, and for each
gap the evidence (queries, screenshots) and the operator change it needs:

| Gap | Where to fix it |
|---|---|
| Missing or dropped label | `assets/monitoring/prometheus/v1/scylladb.servicemonitor.yaml`, with `Test_makeScyllaDBServiceMonitor` in `pkg/controller/scylladbmonitoring/sync_prometheus_test.go` |
| Grafana setting (environment, feature toggle, plugins) | `assets/monitoring/grafana/v1alpha1/configs.cm.yaml` |
| emptyDir size | `assets/monitoring/grafana/v1alpha1/deployment.yaml`, with `Test_makeGrafanaDeployment` in `pkg/controller/scylladbmonitoring/sync_grafana_test.go` |
| Prometheus version prometheus-operator doesn't support yet | `TestPrometheusOperatorCompatibility` in `assets/config/config_test.go` |
