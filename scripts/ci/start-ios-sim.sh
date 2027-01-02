#!/usr/bin/env bash
# Pick the iOS simulator, write its UDID to <dir>/sim, then boot it.
# ci-ios.yml runs this in the background so the boot overlaps the cache restore
# and the build; the test step waits for <dir>/sim and then for the boot.
set -euo pipefail

if [[ $# -ne 1 || -z "$1" ]]; then
  echo "usage: start-ios-sim.sh <dir>" >&2
  exit 2
fi
dir="$1"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

sim="$("$root/scripts/resolve-ios-sim.sh")"
xcrun simctl list devices -j | python3 -c '
import json, sys
udid = sys.argv[1]
for runtime, devices in json.load(sys.stdin)["devices"].items():
    for dev in devices:
        if dev.get("udid") == udid:
            print("simulator: %s on %s" % (dev.get("name"), runtime.rsplit(".", 1)[-1]))
' "$sim" || true
if [[ "${SLIM_SIM:-}" == 1 ]]; then
  GOBIN="$dir/bin" go install github.com/mobai-app/simslim/cmd/simslim@v0.13.0
  echo "simslim installed at $(date -u +%T)"
  "$dir/bin/simslim" on "$sim" --profile "$root/ci/profiles/base-slim.json" \
    || { echo "::warning::simslim failed; using a stock simulator"; xcrun simctl boot "$sim" || true; }
  echo "simslim done at $(date -u +%T)"
fi
echo "$sim" > "$dir/sim.tmp"
mv "$dir/sim.tmp" "$dir/sim"
[[ "${SLIM_SIM:-}" == 1 ]] || xcrun simctl boot "$sim"
