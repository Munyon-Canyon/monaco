#!/usr/bin/env bash
# Keep only what this job used in the Go build cache it saves. Go refreshes an entry's mtime on use only once the
# entry is an hour old and trims only after five days, so every staging commit stacked new entries onto the saved
# cache (7.4 GB, restored by every job). `start`, after the restore, backdates every entry; `finish`, before the
# save, deletes the ones still that old.
set -euo pipefail

cache="$(go env GOCACHE)"
stamp="${RUNNER_TEMP:?}/go-cache-start"
mkdir -p "$cache"

case "${1:-}" in
  start)
    find "$cache" -mindepth 2 -type f -exec touch -d '2 hours ago' {} +
    touch "$stamp"
    ;;
  finish) find "$cache" -mindepth 2 -type f ! -newer "$stamp" -delete ;;
  *)
    echo "usage: keep-used-go-cache.sh start|finish" >&2
    exit 2
    ;;
esac
