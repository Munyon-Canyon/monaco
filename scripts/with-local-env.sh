#!/usr/bin/env bash
# Run a command with the local backend's variables, decrypting nothing: docker compose Postgres and
# NATS, and bin/fakes (FAKES_ADDR, default 127.0.0.1:8099; a journey's QA_FAKES_URL) for every
# upstream. An exported variable wins, then LOCAL_ENV_FILE (default
# ~/.config/monaco/local.env, plain KEY=value lines kept outside the repo), then bin/fakes env.
# Usage: scripts/with-local-env.sh <command> [args...]
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

if [[ $# -lt 1 ]]; then
  echo "usage: scripts/with-local-env.sh <command> [args...]" >&2
  exit 1
fi
if [[ ! -x bin/fakes ]] || [[ -n "$(find apps/backend/cmd/fakes apps/backend/internal/testkit/fakes -name '*.go' -newer bin/fakes -print -quit)" ]]; then
  mkdir -p bin
  go -C apps/backend build -o "$repo_root/bin/fakes" ./cmd/fakes
fi

local_env_file="${LOCAL_ENV_FILE:-${HOME}/.config/monaco/local.env}"
if [[ -f "$local_env_file" ]]; then
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] || continue
    name="${line%%=*}"
    # shellcheck disable=SC2163 # exports the KEY=value the line holds
    [[ -n "${!name+x}" ]] || export "$line"
  done <"$local_env_file"
fi
if [[ -n "${QA_FAKES_URL:-}" && -z "${FAKES_ADDR:-}" ]]; then
  export FAKES_ADDR="${QA_FAKES_URL#http://}"
fi
local_env="$("$repo_root/bin/fakes" env)"
if [[ "$local_env" != *DATABASE_URL=* && -z "${DATABASE_URL:-}" ]]; then
  echo "with-local-env: bin/fakes env printed no DATABASE_URL" >&2
  exit 1
fi
eval "$local_env"
exec "$@"
