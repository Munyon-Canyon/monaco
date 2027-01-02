#!/usr/bin/env bash
# Plants one break at a time in a throwaway clone and checks what scripts/check.sh says. Slow: run it after editing check.sh.
# Usage: planted-breaks.sh
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
clone="$(mktemp -d)/monaco"
trap 'rm -rf "$(dirname "$clone")"' EXIT
"$root/scripts/install-tools.sh" >/dev/null
git clone -q "$root" "$clone"
cp -R "$root/.bin" "$clone/"
cd "$root"
git ls-files -co --exclude-standard -z | xargs -0 tar -cf - | tar -xf - -C "$clone"
cd "$clone"

commit() { git add -A && git -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q --allow-empty -m "$1"; }
commit start
start="$(git rev-parse HEAD)"
base="$start"
ledger=apps/backend/internal/modules/ledger
misses=0

# expect <case> <passes|fails> <text the output must contain> [text it must not contain]
expect() {
  local name="$1" want="$2" text="$3" absent="${4:-}" got=passes verdict=ok
  scripts/check.sh "$base" >out.log 2>&1 || got=fails
  if [[ "$got" != "$want" ]] || ! grep -qF -- "$text" out.log || { [[ -n "$absent" ]] && grep -qF -- "$absent" out.log; }; then
    verdict=WRONG
    misses=$((misses + 1))
    cat out.log
  fi
  printf '%-5s %s: %s with "%s"\n' "$verdict" "$name" "$got" "$(grep -m1 -F -- "$text" out.log | sed 's/^ *//' || true)"
  git reset -q --hard "$start"
  git clean -fdq
  base="$start"
}

echo >>docs/plans/ci-fast.md
expect "docs only" passes "nothing, build only" "tests "

printf 'package http\n\nconst plantedEdit = 1\n\nvar _ = plantedEdit\n' >"$ledger/http/planted.go"
expect "ledger only" passes "./internal/modules/ledger/..." "./internal/platform"

printf '\nvar _ = 1\n' >>apps/backend/internal/platform/errs/errs.go
expect "shared code runs the ledger main flow" passes "./internal/modules/ledger/... (main flow only)"

printf '\nvar _ = 1\n' >>apps/backend/internal/platform/errs/errs.go
sed -i.bak 's/^func TestFlowMain(t \*testing.T) {/&\
	t.Error("planted flow failure")/' "$ledger/app/flow_main_test.go"
commit "break the ledger main flow"
base="$(git rev-parse HEAD)"
printf '\nvar _ = 2\n' >>apps/backend/internal/platform/errs/errs.go
expect "broken main flow, shared code changed" fails "planted flow failure"

printf 'package domain\n\nfunc Planted() int { return 1 }\n' >apps/backend/internal/modules/cabal/domain/planted.go
expect "module with code and no main flow" fails "no TestFlowMain in: cabal"

printf 'package http_test\n\nimport "testing"\n\nfunc TestPlanted(t *testing.T) {\n\tt.Parallel()\n\tt.Error("planted failure")\n}\n' >"$ledger/http/planted_test.go"
expect "failing test" fails "planted failure"

printf 'package http\n\nfunc planted() {}\n' >"$ledger/http/planted.go"
expect "lint error" fails "func planted is unused"

printf 'package http\n\nfunc Planted() int { return 1 } // why\n' >"$ledger/http/planted.go"
expect "comment in Go" fails "planted.go:3: comment not allowed"

printf 'package domain\n\nfunc Planted() int { return missing }\n' >apps/backend/internal/modules/cabal/domain/planted.go
commit "break cabal"
base="$(git rev-parse HEAD)"
printf 'package http\n\nfunc Planted() int { return 1 }\n' >"$ledger/http/planted.go"
expect "compile error in a module the diff did not select" fails "undefined: missing" "./internal/modules/cabal/..."

query="$(git ls-files 'apps/backend/queries/*/*.sql' | head -1)"
printf '\n-- name: Planted :one\nSELECT 1::bigint;\n' >>"$query"
expect "query without its generated Go" fails "does not match queries/ and migrations/. Run: just gen"

git rm -q apps/backend/queries/ranking/leaderboard.sql
expect "deleted query, leftover generated Go" fails "has no queries/ranking/leaderboard.sql, delete it"

printf 'package http\n\nfunc Planted() int { return 1 } // why\n' >"$ledger/http/planted_é.go"
expect "comment in a file with an accent" fails "comment not allowed"

sed -i.bak 's/HTTPStatus/HTTPStatusCode/g' apps/backend/internal/platform/errs/errs.go apps/backend/internal/platform/errs/errs_test.go
expect "renamed shared function, another package's tests" fails "undefined: errs.HTTPStatus"

printf 'package domain\n\nfunc Planted() int { return 1 }\n' >apps/backend/internal/modules/cabal/domain/planted.go
echo >>apps/backend/go.sum
expect "no main flow, everything selected" fails "no TestFlowMain in: cabal"

echo '-- edited' >>apps/backend/migrations/20270101000000_baseline.sql
expect "edited migration" fails "checksum mismatch"

echo 'DROP TABLE users CASCADE;' >apps/backend/migrations/20270102000000_planted.sql
.bin/atlas migrate hash --dir file://apps/backend/migrations
expect "uncommitted migration" fails "atlas lints committed migrations only"

echo 'DROP TABLE users CASCADE;' >apps/backend/migrations/20270102000000_planted.sql
.bin/atlas migrate hash --dir file://apps/backend/migrations
commit "drop users"
base="$start"
expect "destructive migration" fails "destructive changes detected"

base=no-such-ref
expect "unknown base" fails "Not a valid object name no-such-ref"

if [[ -d apps/backend/internal/platform/lint/nogo/cmd/nogo ]]; then
  printf 'package http\n\nfunc Planted() { go func() {}() }\n' >"$ledger/http/planted.go"
  expect "bare go statement" fails "nogo failed"
fi

[[ "$misses" -eq 0 ]] || { echo "$misses cases went wrong" >&2; exit 1; }
