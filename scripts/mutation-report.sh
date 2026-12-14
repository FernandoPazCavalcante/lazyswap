#!/usr/bin/env bash
set -euo pipefail

# Gremlins v0.5.0 treats an empty diff as a request to run every mutation.
base="$(git merge-base HEAD "${BASE_SHA:?}")"
if git diff --quiet "$base" -- '*.go' ':!*_test.go'; then
  echo "No Go changes to mutate." >> "$GITHUB_STEP_SUMMARY"
  exit 0
fi

if timeout --kill-after=10s 5m gremlins unleash --diff "$BASE_SHA" --output=mutation-results.json; then
  jq -r 'if .mutants_killed + .mutants_lived > 0 then
    "Changed lines: \((.test_efficacy * 100 | round) / 100)% efficacy, \(.mutants_killed) killed, \(.mutants_lived) lived."
  else "No mutations scored on changed lines." end' mutation-results.json >> "$GITHUB_STEP_SUMMARY"
else
  status=$?
  if [ "$status" -eq 124 ]; then
    echo "Mutation report incomplete after 5 minutes. Nightly runs the full suite." | tee -a "$GITHUB_STEP_SUMMARY"
  else
    echo "Mutation report failed (exit $status)." >> "$GITHUB_STEP_SUMMARY"
    exit "$status"
  fi
fi
