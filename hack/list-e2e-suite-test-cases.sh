#!/usr/bin/env bash

# list-e2e-suite-test-cases.sh prints the test cases (Ginkgo spec FullTexts)
# selected by a given scylla-operator test suite, one per line, sorted and
# deduplicated. If a label is given, only the test cases carrying it are printed.
# With WITH_LOCATION=true, each test case is prefixed with the repository-relative
# location of its leaf node and a tab, which tells apart test cases with the same text.
#
# Usage:
#   hack/list-e2e-suite-test-cases.sh <exact-suite-name> [<label>]
#
# The suite name must match an entry in pkg/cmd/tests/tests.go exactly; no
# aliases are accepted.

set -euEo pipefail
shopt -s inherit_errexit

if [[ $# -lt 1 || $# -gt 2 ]]; then
    echo "Usage: $0 <exact-suite-name> [<label>]" >&2
    exit 2
fi

suite="$1"
label="${2:-}"
with_location="${WITH_LOCATION:-false}"

for dep in go jq; do
    if ! command -v "${dep}" >/dev/null 2>&1; then
        echo "${dep} is required but not found in PATH" >&2
        exit 2
    fi
done

repo_root="$( cd "$( dirname "${BASH_SOURCE[0]}" )/.." && pwd )"

tmp_dir="$( mktemp -d )"
trap 'rm -rf "${tmp_dir}"' EXIT

# The binary's output is captured and only replayed to stderr if the run fails,
# so a successful invocation produces only the spec list on stdout and nothing on stderr.
binary_log="${tmp_dir}/scylla-operator-tests.log"
if ! (
    cd "${repo_root}"
    go run ./cmd/scylla-operator-tests run \
        --dry-run \
        --artifacts-dir="${tmp_dir}" \
        "${suite}"
) > "${binary_log}" 2>&1; then
    echo "scylla-operator-tests dry-run for suite ${suite} failed; output:" >&2
    cat "${binary_log}" >&2
    exit 1
fi

# Extract FullText: ContainerHierarchyTexts joined by " " + " " + LeafNodeText.
jq -r --arg filter_label "${label}" --arg with_location "${with_location}" --arg repo_root "${repo_root}/" '
    .[0].SpecReports[]
    | select(.LeafNodeType == "It" and .State == "passed")
    | select($filter_label == "" or ([(.ContainerHierarchyLabels // [])[][], (.LeafNodeLabels // [])[]] | index($filter_label)))
    | (((.ContainerHierarchyTexts // []) + [.LeafNodeText]) | join(" ")) as $text
    | if $with_location == "true" then
        "\(.LeafNodeLocation.FileName | ltrimstr($repo_root)):\(.LeafNodeLocation.LineNumber)\t\($text)"
      else
        $text
      end
' "${tmp_dir}/e2e.json" \
    | sort -u
