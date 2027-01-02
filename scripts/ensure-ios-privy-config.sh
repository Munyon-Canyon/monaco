#!/usr/bin/env bash
# The app's Privy, Giphy and API settings are committed in apps/mobile/Config (Info.plist and
# Environments/*.xcconfig), so a build needs nothing written first. `placeholder` stays a no-op
# for the CI workflows that still call it.
set -euo pipefail

case "${1:-}" in
  placeholder) echo "nothing to write: apps/mobile/Config holds the committed app config" ;;
  *)
    echo "usage: ensure-ios-privy-config.sh placeholder (a no-op: apps/mobile/Config is committed)" >&2
    exit 1
    ;;
esac
