#!/usr/bin/env bash
# Draw sample screens in one app launch, and compare them with an earlier run.
#
#   scripts/qa/sheet.sh <name regex> [expected dir]
#
# Names are those of scripts/qa/sample-screens/. It draws the app that a plain build
# (scripts/ios-build) left in .build/DerivedData. Each worktree draws on its own simulator
# (scripts/lane-sim-udid.sh), and warns if that is not slim. It holds a `sim` slot while it runs, so do not
# wrap it in one. It leaves the simulator booted, so the next run starts at once. Shut it down when
# the work is done.
# Pictures go to <primary>/.build/sheets/<worktree>/, and
# `python3 -m http.server 4848 --bind 127.0.0.1 -d <primary>/.build/sheets` shows them all at
# http://localhost:4848/<worktree>/.
# With an expected dir (a copy of an earlier run) every difference is listed and boxed in
# diff/<name>.png, and the script exits 1. "still moving" marks a screen that never came to rest.
# It does not show the keyboard, system sheets and alerts, or how an animation moves: use
# scripts/qa/screens.sh for those.
set -euo pipefail
[[ $# -eq 1 || $# -eq 2 ]] || { sed -n '2,17p' "$0"; exit 2; }

expected=""
if [[ $# -eq 2 ]]; then expected="$(cd "$2" && pwd)"; fi
root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"
if [[ "${MONACO_SHEET_TURN:-}" != 1 ]]; then
  MONACO_SHEET_TURN=1 exec scripts/qa/xcode-lock.sh sim "$root/scripts/qa/sheet.sh" "$1" ${expected:+"$expected"}
fi
primary="$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"
out="$primary/.build/sheets/${root##*/}"
[[ "$expected" != "$out" ]] || { echo "sheet: copy the earlier run first, this run overwrites $out" >&2; exit 2; }
mkdir -p "$out"
rm -f "$out"/*.png "$out"/diff/*.png "$out/report.txt" "$out/results.txt" "$out/index.html"

app=.build/DerivedData/Build/Products/Debug-iphonesimulator/Monaco.app
[[ -d "$app" ]] || { echo "sheet: no app, run scripts/ios-build first" >&2; exit 1; }
[[ -f .build/ios-build.done ]] || { echo "sheet: run scripts/ios-build first" >&2; exit 1; }
edited="$(find apps/mobile/Monaco apps/mobile/Config packages/mobile-core/Sources -type f -newer .build/ios-build.done | sed -n 1p)"
[[ -z "$edited" ]] || { echo "sheet: $edited changed after the last build, run scripts/ios-build again" >&2; exit 1; }

command -v simslim >/dev/null || export MONACO_NO_SIMSLIM=1
udid="$(scripts/lane-sim-udid.sh)" || { echo "sheet: no simulator, run this from a worktree" >&2; exit 1; }
scripts/simslim-ensure.sh check "$udid"
xcrun simctl bootstatus "$udid" -b >/dev/null
simslim verify "$udid" --profile ci/profiles/base-slim.json >/dev/null 2>&1 \
  || echo "sheet: warning: simulator $udid is not slim, drawing on it anyway" >&2

tool=.build/sheet-diff
[[ "$tool" -nt scripts/qa/sheet-diff.swift ]] || xcrun swiftc -O scripts/qa/sheet-diff.swift -o "$tool"

cat scripts/qa/sample-screens/*.txt > "$out/manifest.txt"
xcrun simctl install "$udid" "$app"
bundle="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")"
xcrun simctl launch --console --terminate-running-process "$udid" "$bundle" -MonacoSheetOnly "$1" \
  -MonacoSheetOut "$out" -MonacoSheetManifest "$out/manifest.txt" > "$out/test.log" 2>&1 || true
cat "$out/results.txt" 2>/dev/null || true
grep -qsE '^sheet: [1-9][0-9]* drawn, 0 failed' "$out/results.txt" || { echo "sheet: failed, see $out/results.txt and $out/test.log" >&2; exit 1; }
status=0
grep 'still moving' "$out/results.txt" > "$out/report.txt" || true
if [[ -n "$expected" ]]; then "$tool" "$expected" "$out" "$out/diff" | tee -a "$out/report.txt" || status=$?; fi
{
  echo "<body style='background:#111;color:#eee;font:14px sans-serif'><h1>${root##*/}</h1><pre>$(sed 's/&/\&amp;/g; s/</\&lt;/g' "$out/report.txt")</pre>"
  for png in "$out"/*.png; do
    name="$(basename "$png" .png)"
    src="$name.png"
    [[ -f "$out/diff/$name.png" ]] && src="diff/$name.png"
    echo "<figure style='display:inline-block;margin:8px'><img loading=lazy height=600 src='$src'><figcaption>$name</figcaption></figure>"
  done
} > "$out/index.html"
exit "$status"
