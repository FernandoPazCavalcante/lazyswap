#!/usr/bin/env bash
set -euo pipefail

# Manual runs use the branch selected in the Actions UI. Pushes provide
# the previous master SHA, which can span several commits.
if [[ "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]; then
  if [[ "$GITHUB_REF" == refs/heads/master ]]; then
    BASE_SHA="$(git rev-parse HEAD^)"
  else
    BASE_SHA="$(git rev-parse origin/master)"
  fi
fi

# Avoid building the coverage profile when there are no Go sources to mutate.
base="$(git merge-base HEAD "${BASE_SHA:?}")"
if git diff --quiet "$base" -- '*.go' ':!*_test.go'; then
  echo "No Go changes to mutate." >> "$GITHUB_STEP_SUMMARY"
  exit 0
fi

# Avoid repeating every package test (including keystore encryption) for each
# mutant. Gremlins falls back to the package suite when its map is incomplete.
if timeout --kill-after=10s 5m gremlins unleash --diff "$BASE_SHA" \
    --test-selection --map-workers 2 --output=mutation-results.json; then
  jq -r 'if .mutants_killed + .mutants_lived > 0 then
    [.files[]?.mutations[]?.status] as $statuses |
    ($statuses | map(select(. == "TIMED OUT")) | length) as $timeouts |
    ($statuses | map(select(. == "ERRORED")) | length) as $errors |
    "Changed lines: \((.test_efficacy * 100 | round) / 100)% efficacy, \(.mutants_killed) killed, \(.mutants_lived) lived, \($timeouts) timed out, \($errors) errored."
  else "No mutations scored on changed lines." end' mutation-results.json >> "$GITHUB_STEP_SUMMARY"
else
  status=$?
  if [ "$status" -eq 124 ]; then
    echo "Mutation report incomplete after 5 minutes. Nightly runs the full suite." | tee -a "$GITHUB_STEP_SUMMARY"
  elif [ "$status" -eq 130 ] || [ "$status" -eq 143 ]; then
    echo "Mutation report interrupted." >> "$GITHUB_STEP_SUMMARY"
    exit "$status"
  else
    echo "Mutation report failed (exit $status)." >> "$GITHUB_STEP_SUMMARY"
    exit "$status"
  fi
fi
