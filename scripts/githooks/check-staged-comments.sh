#!/usr/bin/env bash
# Fallback for the no-comments rule until monacoctl and swiftlint exist: refuses added lines that start with // or /*.
# Usage: check-staged-comments.sh path ...
set -euo pipefail

[[ $# -gt 0 ]] || exit 0

hits="$(git diff --cached --unified=0 --no-color -- "$@" \
  | grep -E '^(\+\+\+ |\+[[:space:]]*(//|/\*))' \
  | grep -vE '^\+[[:space:]]*//(go:|nolint| swiftlint:)' \
  | grep -B1 -E '^\+[^+]' || true)"
if [[ -n "$hits" ]]; then
  echo "pre-commit: comments found in staged files. No comments in Go or Swift. Use a better name, a type, a test, or an issue." >&2
  printf '%s\n' "$hits" | grep -v '^--$' >&2
  exit 1
fi
