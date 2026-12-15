#!/usr/bin/env bash
#
# Copyright (C) 2024 ScyllaDB
#

set -euExo pipefail
shopt -s inherit_errexit

function cleanup-bg-jobs() {
  ec=$1
  mapfile -t bg_jobs < <( jobs -p )
  if [[ ${#bg_jobs[@]} -ne 0 ]]; then
    printf "Found %d leftover jobs" "${#bg_jobs[@]}" >> /dev/stderr
    jobs
    printf "Killing %d leftover jobs" "${#bg_jobs[@]}" >> /dev/stderr
    kill "${bg_jobs[@]}"
    echo "Waiting for terminating jobs to finish" >> /dev/stderr
    wait
    exit $(( 127 + ec ))
  fi
}

function cleanup-bg-jobs-on-exit() {
  ec=$?
  cleanup-bg-jobs "${ec}"
}

# generate-name prints the prefix followed by a random suffix, like the API server completes metadata.generateName.
# $1 - prefix, e.g. scylla-operator-
function generate-name() {
  if [[ "$#" -ne 1 ]]; then
    echo -e "Missing arguments.\nUsage: ${FUNCNAME[0]} <prefix>" > /dev/stderr
    exit 1
  fi

  local alphabet='bcdfghjklmnpqrstvwxz2456789'
  local suffix=''
  for _ in {1..5}; do
    suffix+="${alphabet:$(( RANDOM % ${#alphabet} )):1}"
  done
  echo "${1}${suffix}"
}
