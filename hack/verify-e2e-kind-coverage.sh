#!/usr/bin/env bash

# verify-e2e-kind-coverage.sh asserts that every test case of the suites listed
# in covered_suites is selected by exactly one kind suite (a registered suite
# named "kind/*"), unless the spec is excluded with framework.KindUnsupported.
# It also fails on exclusions that have no effect: on specs selected by a kind
# suite, or on specs outside of covered_suites.

set -euEo pipefail
shopt -s inherit_errexit

repo_root="$( cd "$( dirname "${BASH_SOURCE[0]}" )/.." && pwd )"
list_script="${repo_root}/hack/list-e2e-suite-test-cases.sh"

# Suites whose test cases have to run on kind.
covered_suites=(
    "scylla-operator/conformance/parallel"
    "scylla-operator/conformance/multi-datacenter-parallel"
)
# Has to match framework.KindUnsupportedLabelName.
kind_unsupported_label="KindUnsupported"

tmp_dir="$( mktemp -d )"
trap 'rm -rf "${tmp_dir}"' EXIT

suites="$( cd "${repo_root}" && go run ./cmd/scylla-operator-tests list-suites )"
kind_suites="$( grep -E '^kind/' <<< "${suites}" || true )"
if [[ -z "${kind_suites}" ]]; then
    echo "no kind suites (\"kind/*\") are registered; this is unexpected" >&2
    exit 1
fi

covered_raw="${tmp_dir}/covered.raw"
covered_list="${tmp_dir}/covered.list"
excluded_list="${tmp_dir}/excluded.list"
kind_raw="${tmp_dir}/kind.raw"
kind_list="${tmp_dir}/kind.list"
kind_located="${tmp_dir}/kind.located"

# Test cases are keyed by their location and text, as specs in different files can share the same text. Each line of
# the lists is "<location>\t<text>".
touch "${covered_raw}"
for suite in "${covered_suites[@]}"; do
    echo "Listing test cases for suite ${suite}..." >&2
    suite_list="${tmp_dir}/suite.list"
    WITH_LOCATION=true "${list_script}" "${suite}" > "${suite_list}"
    if [[ ! -s "${suite_list}" ]]; then
        echo "the \"${suite}\" suite produced no test cases; this is unexpected" >&2
        exit 1
    fi
    cat "${suite_list}" >> "${covered_raw}"
done
sort -u "${covered_raw}" -o "${covered_list}"

echo "Listing test cases excluded from kind..." >&2
WITH_LOCATION=true "${list_script}" all "${kind_unsupported_label}" > "${excluded_list}"

# Each line is "<location>\t<text>\t<suite>".
touch "${kind_located}"
while IFS= read -r suite; do
    echo "Listing test cases for suite ${suite}..." >&2
    WITH_LOCATION=true "${list_script}" "${suite}" | awk -v suite="${suite}" '{ print $0 "\t" suite }' >> "${kind_located}"
done <<< "${kind_suites}"
cut -f 1,2 "${kind_located}" > "${kind_raw}"
sort -u "${kind_raw}" -o "${kind_list}"

failed=false

overlapping="$( awk -F '\t' '
    { key = $1 "\t" $2; suites[key] = (key in suites) ? suites[key] ", " $3 : $3; count[key]++ }
    END { for (key in count) if (count[key] > 1) { split(key, k, "\t"); print k[2] " (" k[1] "; " suites[key] ")" } }
' "${kind_located}" | sort )"
if [[ -n "${overlapping}" ]]; then
    echo >&2
    echo "FAIL: the following test case(s) are selected by more than one kind suite:" >&2
    sed 's/^/  /' <<< "${overlapping}" >&2
    echo "Keep each of them in a single kind suite." >&2
    failed=true
fi

uncovered="$( comm -23 "${covered_list}" "${kind_list}" | comm -23 - "${excluded_list}" )"
if [[ -n "${uncovered}" ]]; then
    echo >&2
    echo "FAIL: the following test case(s) aren't selected by any kind suite:" >&2
    awk -F '\t' '{ print "  " $2 " (" $1 ")" }' <<< "${uncovered}" >&2
    echo "Add them to a kind suite, or exclude them with framework.KindUnsupported and a reason." >&2
    failed=true
fi

stale="$( comm -12 "${excluded_list}" "${kind_list}" )"
if [[ -n "${stale}" ]]; then
    echo >&2
    echo "FAIL: the following test case(s) are excluded with framework.KindUnsupported, but are selected by a kind suite:" >&2
    awk -F '\t' '{ print "  " $2 " (" $1 ")" }' <<< "${stale}" >&2
    echo "Drop the exclusion." >&2
    failed=true
fi

not_covered="$( comm -23 "${excluded_list}" "${covered_list}" )"
if [[ -n "${not_covered}" ]]; then
    echo >&2
    echo "FAIL: the following test case(s) are excluded with framework.KindUnsupported, but aren't in any of: ${covered_suites[*]}" >&2
    awk -F '\t' '{ print "  " $2 " (" $1 ")" }' <<< "${not_covered}" >&2
    echo "Drop the exclusion." >&2
    failed=true
fi

if [[ "${failed}" == "true" ]]; then
    exit 1
fi

echo "All test cases of ${covered_suites[*]} are selected by exactly one kind suite or excluded from kind." >&2
