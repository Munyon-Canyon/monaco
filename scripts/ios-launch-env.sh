#!/usr/bin/env bash
# Source before `xcrun simctl launch`: passes launch-time overrides to the app as SIMCTL_CHILD_*.
#   MONACO_API_BASE_URL  point a Debug build at staging or a tunnel without rebuilding
#   MONACO_ENVIRONMENT   the environment the app reports
#   MONACO_DEV_USER      sign in as this local user with a dev token (local backend only)
# The Privy app ids come from the build's Info.plist, so nothing here is a secret.

ios_launch_env() {
  local root user="${MONACO_DEV_USER:-}"
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  if [[ -n "${MONACO_API_BASE_URL:-}" ]]; then
    export SIMCTL_CHILD_MONACO_API_BASE_URL="$MONACO_API_BASE_URL"
  fi
  if [[ -n "${MONACO_ENVIRONMENT:-}" ]]; then
    export SIMCTL_CHILD_MONACO_ENVIRONMENT="$MONACO_ENVIRONMENT"
  fi
  if [[ -n "$user" ]]; then
    if [[ ! -x "$root/bin/monacoctl" ]]; then
      echo "run just build backend first" >&2
      return 1
    fi
    # monacoctl refuses MONACO_ variables it does not know.
    SIMCTL_CHILD_MONACO_DEV_TOKEN="$(
      unset MONACO_API_BASE_URL MONACO_ENVIRONMENT MONACO_DEV_USER
      "$root/scripts/with-local-env.sh" "$root/bin/monacoctl" dev token --user "$user" --ttl 168h
    )" || return 1
    export SIMCTL_CHILD_MONACO_DEV_TOKEN
  fi
}
