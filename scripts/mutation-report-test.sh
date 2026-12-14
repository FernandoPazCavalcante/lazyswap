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
  [[ "$*" == "--kill-after=10s 5m gremlins unleash --diff $BASE_SHA --test-selection --map-workers 2 --output=mutation-results.json" ]] || return 88
  cat > mutation-results.json <<'JSON'
{"test_efficacy":75,"mutants_killed":3,"mutants_lived":1,
 "files":[{"mutations":[{"status":"TIMED OUT"},{"status":"ERRORED"},{"status":"LIVED"}]}]}
JSON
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
grep -q '1 timed out, 1 errored' summary
RESULT=124 bash "$report" >/dev/null
grep -q 'incomplete after 5 minutes' summary
status=0
RESULT=130 bash "$report" || status=$?
test "$status" -eq 130
grep -q 'Mutation report interrupted' summary
status=0
RESULT=9 bash "$report" || status=$?
test "$status" -eq 9
grep -q 'failed (exit 9)' summary

# Exercise the installed binary. A second signal during coverage used to
# panic in os/signal instead of reporting an interrupted run.
unset -f timeout
printf 'module example.org/cancel\n\ngo 1.26\n' > go.mod
cat >> example.go <<'GO'
func Positive(n int) bool { return n > 0 }
GO
cat > example_test.go <<'GO'
package example

import (
    "os"
    "testing"
    "time"
)

func TestHoldCoverage(t *testing.T) {
    if err := os.WriteFile(os.Getenv("READY"), nil, 0600); err != nil {
        t.Fatal(err)
    }
    time.Sleep(2 * time.Second)
}
GO
READY="$tmp/ready" gremlins unleash --dry-run >run.log 2>&1 &
pid=$!
for attempt in {1..600}; do
  if [[ -f ready ]] || ! kill -0 "$pid" 2>/dev/null; then break; fi
  sleep 0.1
done
if [[ ! -f ready ]]; then
  kill -TERM "$pid" 2>/dev/null || true
  cat run.log
  exit 1
fi
kill -INT "$pid"
sleep 0.1
kill -TERM "$pid" 2>/dev/null || true
status=0
wait "$pid" || status=$?
if grep -q 'panic:' run.log || [[ "$status" != 130 && "$status" != 143 ]]; then
  cat run.log
  echo "Unexpected Gremlins cancellation status: $status" >&2
  exit 1
fi
