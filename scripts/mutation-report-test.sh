#!/usr/bin/env bash
# Exercise the CI wrapper without mutating the application.
set -euo pipefail
report="$(cd "$(dirname "$0")" && pwd)/mutation-report.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
unset GIT_DIR GIT_WORK_TREE
git init -q
git -c user.name=Test -c user.email=test@example.invalid commit -qm base --allow-empty
export BASE_SHA="$(git rev-parse HEAD)" GITHUB_STEP_SUMMARY="$tmp/summary"

# Match the pinned Gremlins JSON schema and verify the command budget.
timeout() {
  [[ "$*" == "--kill-after=10s 5m gremlins unleash --diff $BASE_SHA --output=mutation-results.json" ]] || return 88
  echo '{"test_efficacy":75,"mutants_killed":3,"mutants_lived":1}' > mutation-results.json
  return "${RESULT:-0}"
}
export -f timeout
bash "$report"
grep -q 'No Go changes' summary
test ! -e mutation-results.json

echo 'package example' > example.go
git add example.go
bash "$report"
grep -q '75% efficacy, 3 killed, 1 lived' summary
RESULT=124 bash "$report"
grep -q 'incomplete after 5 minutes' summary
status=0
RESULT=9 bash "$report" || status=$?
test "$status" -eq 9
grep -q 'failed (exit 9)' summary
