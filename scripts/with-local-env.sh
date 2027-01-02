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
if [[ ! -x bin/fakes ]]; then
  echo "bin/fakes is missing: run just build backend first" >&2
  exit 1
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
eval "$("$repo_root/bin/fakes" env)"
exec "$@"
