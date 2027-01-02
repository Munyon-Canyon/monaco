set shell := ["bash", "-euo", "pipefail", "-c"]

export PATH := justfile_directory() / ".bin:" + env("PATH")

default:
    @just --list

# Install the pinned golangci-lint, sqlc and atlas into .bin/
tools:
    ./scripts/install-tools.sh

# The PR check: build everything; vet, lint and test what changed since a base ref
check base='origin/mvp':
    ./scripts/check.sh {{base}}

# The full run: build, vet, lint and race-test everything, crash points included
full:
    ./scripts/full.sh

[working-directory: 'apps/backend']
build:
    go build ./...

# Run tests for the given packages, or for all of them
[working-directory: 'apps/backend']
test *packages='./...':
    go test {{packages}}

[working-directory: 'apps/backend']
lint:
    golangci-lint run ./...

[working-directory: 'apps/backend']
fmt:
    golangci-lint fmt ./...

# Generate Go from queries/<module>/*.sql; `just gen diff` only compares
[working-directory: 'apps/backend']
gen command='generate':
    #!/usr/bin/env bash
    set -euo pipefail
    config="$(mktemp ./.sqlc.XXXXXX)"
    trap 'rm -f "$config"' EXIT
    active=0
    while IFS= read -r line; do
      if [[ "$line" =~ queries:\ (queries/[a-z]+) ]]; then
        compgen -G "${BASH_REMATCH[1]}/*.sql" >/dev/null || continue
        active=$((active + 1))
      fi
      printf '%s\n' "$line" >>"$config"
    done <sqlc.yaml
    if [[ "$active" -eq 0 ]]; then
      echo "no queries yet, nothing to generate"
      exit 0
    fi
    sqlc {{command}} -f "$config"

# Lint the committed migrations added since a base ref
migrate-lint base='origin/mvp':
    atlas migrate lint --config file://apps/backend/atlas.hcl --env local --dir file://apps/backend/migrations --git-base {{base}}
