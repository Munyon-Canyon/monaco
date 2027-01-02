#!/usr/bin/env bash
# The full run on each push to mvp (`just full`): the whole tree built, vetted, linted and tested with the race
# detector, then tested again with the crash points compiled in. Slow steps warn and never fail.
set -euo pipefail

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="$root/.bin:$PATH"
cd "$root/apps/backend"

rows=()
warnings=()
failed=()
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# step <name> <budget in seconds, from docs/plans/ci-fast.md> <command...>: a failure is kept and the next step runs.
step() {
  local name="$1" budget="$2" began="$SECONDS" result=ok seconds
  shift 2
  printf '\n--- %s: %s\n' "$name" "$*"
  "$@" || { result=FAILED; failed+=("$name"); }
  seconds=$((SECONDS - began))
  rows+=("$(printf '%-12s %8s %8s  %s' "$name" "$seconds" "$budget" "$result")")
  [[ "$seconds" -le "$budget" ]] || warnings+=("$name took $seconds s, over its $budget s budget")
}

setup() {
  "$root/scripts/install-tools.sh" || return 1
  [[ -n "${MONACO_TEST_DATABASE_URL:-}" ]] || "$root/scripts/test-postgres.sh"
}

race_tests() {
  # CI saves the default Go cache for PR runs, which never use race builds, so those go elsewhere.
  if [[ -n "${CI:-}" ]]; then export GOCACHE="$tmp/race-cache"; fi
  go test -race -shuffle=on -vet=off "$@" ./...
}

step setup 15 setup
step build 20 go build ./...
step vet 20 go vet ./...
step lint 20 golangci-lint run ./...
step race 25 race_tests
step faultpoints 25 race_tests -tags faultpoints

printf '\n%-12s %8s %8s  %s\n' step seconds budget result
printf '%s\n' "${rows[@]}"
printf '%-12s %8s\n' total "$SECONDS"
prefix='warning: '
[[ -z "${GITHUB_ACTIONS:-}" ]] || prefix='::warning::'
for warning in ${warnings[@]+"${warnings[@]}"}; do echo "$prefix$warning"; done

if [[ ${#failed[@]} -gt 0 ]]; then
  echo "full run failed: ${failed[*]}" >&2
  exit 1
fi
echo "full run passed"
