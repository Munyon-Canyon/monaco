#!/usr/bin/env bash
# The check for a PR into mvp, run before a push (`just check`) and by CI.
# Builds everything; vets, lints and tests only what changed since the base ref. Slow steps warn and never fail.
# Usage: check.sh [--base <ref>]   (default origin/mvp)
set -euo pipefail

base=origin/mvp
if [[ $# -eq 2 && "$1" == --base && -n "$2" ]]; then
  base="$2"
elif [[ $# -ne 0 ]]; then
  echo "usage: check.sh [--base <ref>]" >&2
  exit 2
fi

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="$root/.bin:$PATH"
cd "$root/apps/backend"

# Seconds, from docs/plans/ci-fast.md.
setup_budget=15
compile_budget=20
tests_budget=25
total_budget=60

nogo=internal/platform/lint/nogo/cmd/nogo
packages=()
flows=()
flow_run=""
names=()
pids=()
failed=()

tmp="$(mktemp -d)"
set -m
cleanup() {
  for pid in ${pids[@]+"${pids[@]}"}; do kill -- "-$pid" 2>/dev/null || true; done
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# start <name> <budget> <command...>: runs in the background; finish prints the output of a failed step.
start() {
  local name="$1" TIMEFORMAT=%1R
  echo "$2" >"$tmp/$name.budget"
  shift 2
  { time "$@" >"$tmp/$name.log" 2>&1; } 2>"$tmp/$name.time" </dev/null &
  names+=("$name")
  pids+=($!)
}

finish() {
  for i in "${!pids[@]}"; do
    [[ -n "${pids[$i]}" ]] || continue
    if ! wait "${pids[$i]}"; then
      failed+=("${names[$i]}")
      printf '\n--- %s failed\n' "${names[$i]}"
      grep -vE '^(=== |PASS$| *--- (PASS|SKIP))' "$tmp/${names[$i]}.log" || true
    fi
    pids[i]=""
  done
}

changed() {
  git diff --name-only --no-renames --relative "$merge_base" -- "$@"
  git ls-files --others --exclude-standard -- "$@"
}

prepare() {
  local tools=(./cmd/ciselect ./cmd/monacoctl)
  [[ ! -d "$nogo" ]] || tools+=("./$nogo")
  "$root/scripts/install-tools.sh"
  go build -o "$root/.bin/" "${tools[@]}"
}

pick_packages() {
  local picks pattern run module empty="" without_flow=""
  picks="$(ciselect --base "$base")"
  echo "selected since $base:"
  [[ -n "$picks" ]] || echo "  nothing, build only"
  while read -r pattern run; do
    [[ -n "$pattern" ]] || continue
    if [[ "$pattern" == ./internal/modules/* ]]; then
      module="${pattern%/...}"
      if ! grep -rhvE '^(package .*)?$' --include='*.go' --exclude='*.gen.go' "$module" >/dev/null; then
        empty+=" ${module##*/}"
        [[ -z "$run" ]] || continue
      elif ! grep -rq --include='*_test.go' '^func TestFlowMain(' "$module"; then
        without_flow+=" ${module##*/}"
      fi
    fi
    if [[ -n "$run" ]]; then
      flow_run="$run"
      flows+=("$pattern")
      echo "  $pattern (main flow only)"
    else
      packages+=("$pattern")
      echo "  $pattern"
    fi
  done <<<"$picks"
  [[ -z "$empty" ]] || echo "no main flow expected yet, no code in:$empty"
  if [[ -n "$without_flow" ]]; then
    echo "error: no TestFlowMain in:$without_flow. Add one to the module's app package" >&2
    return 1
  fi
}

generated_hash() { find internal -name '*.gen.go' -print0 | sort -z | xargs -0 shasum; }

# Compares before and after instead of with HEAD, so generated code that is right but not yet committed passes.
check_generated() {
  local before
  before="$(generated_hash)"
  just gen
  [[ "$(generated_hash)" != "$before" ]] || return 0
  echo "the generated Go did not match queries/ and migrations/; just gen has now updated it, commit the result:"
  git status --short -- internal
  return 1
}

run_tests() {
  local flags=(-v -vet=off) status=0
  [[ -n "${MONACO_TEST_DATABASE_URL:-}" ]] || "$root/scripts/test-postgres.sh" || return 1
  # go test never caches a shuffled run, so only CI shuffles.
  [[ -z "${CI:-}" ]] || flags+=(-shuffle=on)
  if [[ ${#packages[@]} -gt 0 ]]; then go test "${flags[@]}" "${packages[@]}" || status=1; fi
  if [[ ${#flows[@]} -gt 0 ]]; then go test "${flags[@]}" -run "$flow_run" "${flows[@]}" || status=1; fi
  return "$status"
}

print_summary() {
  local name seconds budget result
  printf '\n%-12s %8s %8s  %s\n' step seconds budget result
  for name in "${names[@]}"; do
    seconds="$(tail -1 "$tmp/$name.time")"
    budget="$(cat "$tmp/$name.budget")"
    result=ok
    [[ " ${failed[*]-} " != *" $name "* ]] || result=FAILED
    printf '%-12s %8s %8s  %s\n' "$name" "$seconds" "$budget" "$result"
    [[ "${seconds%.*}" -lt "$budget" ]] || echo "$name took ${seconds} s, over its $budget s budget" >>"$tmp/warnings"
  done
  printf '%-12s %8s %8s\n' total "$SECONDS" "$total_budget"
  [[ "$SECONDS" -le "$total_budget" ]] || echo "the check took $SECONDS s, over $total_budget s" >>"$tmp/warnings"
  if [[ -f "$tmp/tests.log" ]]; then
    grep -oE '^ *--- PASS: .*\(([2-9]|[0-9]{2,})\.[0-9]+s\)' "$tmp/tests.log" | tr -d '()' | sort -rnk4 |
      awk 'NR == 1 { slowest = $3 " " $4 } END { if (NR) print NR " tests took over 2 s, slowest " slowest }' >>"$tmp/warnings" || true
    grep -h '^testkit: warning' "$tmp/tests.log" | sort -u >>"$tmp/warnings" || true
  fi
  if [[ -s "$tmp/warnings" ]]; then sed 's/^/warning: /' "$tmp/warnings"; fi
}

merge_base="$(git merge-base "$base" HEAD)"
start setup "$setup_budget" prepare
finish
[[ ${#failed[@]} -eq 0 ]] || exit 1
pick_packages

# sqlc rewrites Go files, so it runs before anything compiles them.
if [[ -n "$(changed queries migrations sqlc.yaml)" ]]; then
  start generated "$setup_budget" check_generated
  finish
fi

start build "$compile_budget" go build ./...
if [[ ${#packages[@]} -gt 0 ]]; then
  start vet "$compile_budget" go vet "${packages[@]}"
  start lint "$compile_budget" golangci-lint run --allow-parallel-runners "${packages[@]}"
  if [[ -d "$nogo" ]]; then
    start nogo "$compile_budget" nogo "${packages[@]}"
  else
    echo "skipped nogo: $nogo does not exist yet"
  fi
fi
go_files=()
while IFS= read -r file; do
  [[ "$file" == */testdata/* || ! -f "$file" ]] || go_files+=("$file")
done < <(changed '*.go')
[[ ${#go_files[@]} -eq 0 ]] || start comments "$compile_budget" monacoctl lint comments "${go_files[@]}"
[[ -z "$(changed migrations atlas.hcl)" ]] || start migrations "$compile_budget" just migrate-lint "$base"
[[ -z "$(git status --porcelain -- migrations)" ]] || echo "atlas lints committed migrations only, commit yours and rerun" >>"$tmp/warnings"
[[ -z "$(changed api)" ]] || echo "skipped the API spec check: none exists yet"
[[ $((${#packages[@]} + ${#flows[@]})) -eq 0 ]] || start tests "$tests_budget" run_tests
finish

print_summary
if [[ ${#failed[@]} -gt 0 ]]; then
  echo "check failed: ${failed[*]}" >&2
  exit 1
fi
echo "check passed"
