#!/usr/bin/env bash
# Screenshot every Debug sample-harness screen listed in scripts/qa/sample-screens/.
#
#   scripts/qa/screens.sh --check                       # manifest covers every harness?
#   scripts/qa/screens.sh <sim udid> <Monaco.app> <dir> # install, launch each screen, shoot
#
# The manifest is every file of scripts/qa/sample-screens/, one line per screen: <name> <launch arguments...>.
# Each file holds the lines of one harness flag, so two lanes on two screens never edit the same file.
# The manifest is the only list of screens. --check reads the app sources and fails both ways.
# Forward: a `-Monaco…Sample`/`…Gallery` or `-…Harness` launch flag, or a scenario of a
# `…Sample…` enum in a file that declares a SampleHarnessEntry, has no manifest line. Reverse: a
# manifest line (outside the generated block) launches a flag no harness file reads, a scenario
# that file does not know, or a further -Monaco flag no app source reads, so the shot would be
# the login screen. It also fails when a `-MonacoFlow <id> <outcome>` line of the generated block
# has no SampleHarnessEntry that reads Flow<id>Scenario.matching. -MonacoSampleAct and
# -MonacoSampleScroll are shared flags that no manifest line carries, so the forward check skips
# them. It fails too when a flag is spread over two files, a file holds two flags, or two lines share
# a name. The Journeys CI job runs it.
# Capture runs the check too and exits 1 when a screen failed to launch or shoot, or the check
# failed.
#
# Capture launches each line with -MonacoSampleAct and waits for the app to write the marker
# monaco-sample-drawn in its tmp directory, which the sample screen does when it appears. A line
# whose marker never appears (sign-in, the splash or a crash) is not shot and counts as failed,
# as does a line whose app is gone after the shot. Shots with the same bytes are listed at the end
# as a warning that does not change the exit code.
#
# MONACO_QA_SCREEN_TIMEOUT: seconds to wait for the marker after launch (default 20).
# MONACO_QA_SCREEN_SETTLE: seconds to wait after the screen drew before the shot (default 3).
# MONACO_QA_SCREEN_ONLY: extended regex; capture shoots only the manifest lines whose name matches
# it, and --check still checks the whole manifest. `scripts/qa/parity.py frames --regex` prints the
# one that picks F's launch frames.
set -uo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
manifest=("$root"/scripts/qa/sample-screens/*.txt)
app_src="$root/apps/mobile/Monaco"
core_src="$root/packages/mobile-core/Sources"
settle="${MONACO_QA_SCREEN_SETTLE:-3}"
timeout="${MONACO_QA_SCREEN_TIMEOUT:-20}"
only="${MONACO_QA_SCREEN_ONLY:-}"

entries() { # name<TAB>args, comments and blank lines dropped
  sed -E 's/#.*//' "${manifest[@]}" | awk 'NF { name=$1; $1=""; sub(/^ +/, ""); print name "\t" $0 }'
}

selected() { # entries, narrowed to the names matching MONACO_QA_SCREEN_ONLY when it is set
  if [[ -n "$only" ]]; then entries | awk -F'\t' -v re="$only" '$1 ~ re'; else entries; fi
}

manifest_args="" # check() points this at a file of the manifest's args, one line each

in_manifest() { # every argument appears, in order, on one manifest line
  local pattern="(^|[[:space:]])$1"; shift
  local arg
  for arg in "$@"; do pattern="${pattern}[[:space:]]+${arg}"; done
  if [[ -n "$manifest_args" ]]; then
    grep -E "$pattern([[:space:]]|\$)" "$manifest_args" >/dev/null
  else
    entries | cut -f2 | grep -E "$pattern([[:space:]]|\$)" >/dev/null
  fi
}

# Cases of `enum …Sample…: String, CaseIterable` in one file, as their launch values.
enum_cases() {
  awk '
    /enum [A-Za-z0-9_]*Sample[A-Za-z0-9_]*: String, CaseIterable/ { inside=1; depth=0 }
    inside {
      line=$0
      before=depth
      opens=gsub(/\{/, "{", line); closes=gsub(/\}/, "}", line)
      depth += opens - closes
      if ($1 == "case") if (before == 1) {
        sub(/^[[:space:]]*case[[:space:]]+/, "")
        n=split($0, parts, ",")
        for (i=1; i<=n; i++) {
          c=parts[i]; gsub(/^[[:space:]]+|[[:space:]]+$/, "", c)
          if (c ~ /=/) { sub(/^[^"]*"/, "", c); sub(/".*$/, "", c) }
          if (c != "") print c
        }
      }
      if (depth <= 0 && closes > 0) inside=0
    }' "$1"
}

# Flow id and outcome of each line in the block that cmd/gen flows writes.
flow_scenarios() {
  awk '
    /^# BEGIN generated flow scenarios$/ { inside=1; next }
    /^# END generated flow scenarios$/ { inside=0 }
    inside && $2 == "-MonacoFlow" { print $3, $4 }' "${manifest[@]}"
}

# Manifest lines outside the generated flow block, as name<TAB>args.
hand_entries() {
  awk '
    /^# BEGIN generated flow scenarios$/ { skip=1 }
    /^# END generated flow scenarios$/ { skip=0 }
    { sub(/#.*/, "") }
    !skip && NF { name=$1; $1=""; sub(/^ +/, ""); print name "\t" $0 }' "${manifest[@]}"
}

check() {
  local missing=0 flag file flags count scenario id outcome harnesses index
  harnesses="$(grep -rlE ':[[:space:]]*SampleHarnessEntry\b' "$app_src" --include='*.swift')"
  index="$(mktemp -d "${TMPDIR:-/tmp}/screens-check.XXXXXX")"
  entries | cut -f2 > "$index/args"
  manifest_args="$index/args"

  awk '
    { sub(/#.*/, "") }
    !NF { next }
    { file=FILENAME; sub(/.*\//, "", file) }
    $1 in name { print "screens: " $1 " is in " name[$1] " and " file > "/dev/stderr"; bad=1 }
    { name[$1]=file }
    ($2, file) in seen { next }
    $2 in home { print "screens: " $2 " has lines in " home[$2] " and " file ", keep them in one file" > "/dev/stderr"; bad=1 }
    file in flag { print "screens: " file " holds " flag[file] " and " $2 ", give each flag its own file" > "/dev/stderr"; bad=1 }
    { seen[$2, file]=1; home[$2]=file; flag[file]=$2 }
    END { exit bad }' "${manifest[@]}" || missing=1

  while read -r flag; do
    if ! in_manifest "$flag"; then
      echo "screens: $flag has no line in scripts/qa/sample-screens/" >&2
      missing=1
    fi
  done < <(grep -rhoE '"-(Monaco[A-Za-z]*(Sample|Gallery)[A-Za-z]*|[a-z][A-Za-z]*Harness)"' "$app_src" --include='*.swift' | tr -d '"' | grep -vxE -- '-MonacoSample(Act|Scroll)' | sort -u)

  # $harnesses is split on purpose: app source paths have no spaces.
  # shellcheck disable=SC2086
  while read -r file; do
    flags="$(grep -oE '"-(Monaco[A-Za-z]*(Sample|Gallery)[A-Za-z]*|[a-z][A-Za-z]*Harness)"' "$file" | tr -d '"' | sort -u)"
    count="$(printf '%s\n' "$flags" | grep -c .)"
    if [[ "$count" != 1 ]]; then
      echo "screens: $(basename "$file") has a scenario enum but $count sample flags; cannot pair them" >&2
      missing=1
      continue
    fi
    while read -r scenario; do
      if ! in_manifest "$flags" "$scenario"; then
        echo "screens: $flags $scenario has no line in scripts/qa/sample-screens/" >&2
        missing=1
      fi
    done < <(enum_cases "$file")
  done < <(grep -lE 'enum [A-Za-z0-9_]*Sample[A-Za-z0-9_]*: String, CaseIterable' $harnesses)

  # Reverse: the flag must be read by a harness file, the scenario by that file or the mobile-core
  # preview sources it forwards to, and every further -Monaco flag by some app source. The harness
  # literals, the words after `case` and the app's -Monaco literals are indexed once, then every
  # manifest line is judged in one awk pass.
  # shellcheck disable=SC2086
  grep -oHE '"[^"]*"' $harnesses | sed -E 's/^([^:]*):"(.*)"$/\1\t\2/' > "$index/literal"
  # shellcheck disable=SC2086
  grep -HE 'case[[:space:]]' $harnesses | awk '{
    i=index($0, ":"); file=substr($0, 1, i-1); line=substr($0, i+1)
    sub(/^[^c]*case[[:space:]]/, "", line)
    n=split(line, w, /[^A-Za-z0-9_]+/)
    for (j=1; j<=n; j++) if (w[j] != "") print file "\t" w[j]
  }' > "$index/case"
  grep -rhoE 'case[[:space:]]+[A-Za-z0-9_]+' "$core_src" --include='*.swift' | awk '{print $2}' | sort -u > "$index/corecase"
  grep -rhoE '"-Monaco[^"]*"' "$app_src" --include='*.swift' | tr -d '"' | sort -u > "$index/applit"
  hand_entries | awk -F'\t' -v literal="$index/literal" -v cases="$index/case" -v corecase="$index/corecase" -v applit="$index/applit" '
    BEGIN {
      while ((getline l < literal) > 0) { i=index(l, "\t"); f=substr(l, 1, i-1); v=substr(l, i+1); L[f, v]=1; if (!(v in H)) H[v]=f; else H[v]=H[v] "\n" f }
      while ((getline l < cases) > 0) { i=index(l, "\t"); C[substr(l, 1, i-1), substr(l, i+1)]=1 }
      while ((getline l < corecase) > 0) K[l]=1
      while ((getline l < applit) > 0) A[l]=1
    }
    {
      name=$1; args=$2; n=split(args, a, " "); first=a[1]; second=(n >= 2 ? a[2] : "")
      if (!(first in H)) { print "screens: " name " launches " args ", which no harness reads" > "/dev/stderr"; missing=1; next }
      if (second != "" && second !~ /^-/) {
        found=0; m=split(H[first], files, "\n")
        for (j=1; j<=m; j++) if ((files[j], second) in L || (files[j], second) in C) found=1
        if (!found && !(second in K)) { print "screens: " name " launches " args ", which no harness reads" > "/dev/stderr"; missing=1; next }
      }
      for (j=2; j<=n; j++) if (a[j] ~ /^-Monaco/ && a[j] != first && !(a[j] in A)) {
        print "screens: " name " launches " args ", which no harness reads" > "/dev/stderr"; missing=1; break
      }
    }
    END { exit missing }' || missing=1

  # shellcheck disable=SC2086
  grep -ohE 'Flow[0-9A-Za-z]+Scenario\.matching\(' $harnesses | sort -u > "$index/flows"
  while read -r id outcome; do
    if ! grep -qxF "Flow${id}Scenario.matching(" "$index/flows"; then
      echo "screens: -MonacoFlow $id $outcome has no harness entry" >&2
      missing=1
    fi
  done < <(flow_scenarios)

  rm -rf "$index"
  manifest_args=""
  (( missing == 0 )) && echo "screens: manifest covers every sample harness ($(entries | wc -l | tr -d ' ') screens)"
  return "$missing"
}

capture() {
  local sim="$1" app="$2" dir="$3" bundle container name args failed=0 shot=0
  [[ -d "$app" ]] || { echo "screens: no app at $app" >&2; return 1; }
  bundle="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")" || return 1
  mkdir -p "$dir"
  "$root/scripts/simslim-ensure.sh" check "$sim" || echo "screens: warning: $sim is not slim, shooting on it anyway" >&2
  xcrun simctl install "$sim" "$app" </dev/null || { echo "screens: install failed" >&2; return 1; }
  container="$(xcrun simctl get_app_container "$sim" "$bundle" data </dev/null)" || { echo "screens: no app container" >&2; return 1; }

  local marker="$container/tmp/monaco-sample-drawn" shots=()
  while IFS=$'\t' read -r name args; do
    local start=$SECONDS took waited=0
    xcrun simctl terminate "$sim" "$bundle" </dev/null >/dev/null 2>&1
    rm -f "$marker"
    # $args is split on purpose: it is a list of launch arguments with no spaces inside.
    # shellcheck disable=SC2086
    if ! xcrun simctl launch "$sim" "$bundle" $args -MonacoSampleAct </dev/null >/dev/null; then
      took=$((SECONDS - start))
      echo "screens: $name ${took}s did not launch"
      failed=$((failed + 1)); continue
    fi
    while [[ ! -e "$marker" ]] && (( waited < timeout )); do sleep 1; waited=$((waited + 1)); done
    if [[ ! -e "$marker" ]]; then
      echo "screens: $name never drew a sample screen (sign-in, splash or a crash)"
      failed=$((failed + 1)); continue
    fi
    sleep "$settle"
    if xcrun simctl io "$sim" screenshot --type=png "$dir/$name.png" </dev/null >/dev/null 2>&1; then
      took=$((SECONDS - start))
      shot=$((shot + 1))
      shots+=("$name")
      echo "screens: $name ${took}s"
    else
      took=$((SECONDS - start))
      echo "screens: $name ${took}s could not be shot"
      failed=$((failed + 1))
    fi
    if ! app_running "$sim" "$bundle"; then
      echo "screens: $name crashed after it drew"
      failed=$((failed + 1))
    fi
  done < <(selected)
  xcrun simctl terminate "$sim" "$bundle" </dev/null >/dev/null 2>&1

  echo "screens: $shot shot, $failed failed, in $dir"
  same_pictures "$dir" "${shots[@]+"${shots[@]}"}"
  check || failed=$((failed + 1))
  (( failed == 0 ))
}

# A probe that fails to run proves nothing; only a successful probe without the app says it died.
app_running() {
  local out gone=0
  for _ in 1 2 3; do
    if out="$(xcrun simctl spawn "$1" launchctl list </dev/null 2>/dev/null)"; then
      gone=1
      grep -q "UIKitApplication:$2" <<<"$out" && return 0
    fi
    sleep 1
  done
  return "$gone"
}

# Warn for every group of shots with the same bytes: usually one harness drew the wrong screen.
same_pictures() {
  local dir="$1" name sum prev=""
  shift
  for name in "$@"; do echo "$(shasum "$dir/$name.png" | cut -d" " -f1) $name"; done | sort | while read -r sum name; do
    if [[ -n "$prev" && "${prev% *}" == "$sum" ]]; then
      echo "screens: ${prev#* } and $name are the same picture"
    fi
    prev="$sum $name"
  done
}

case "${1:-}" in
  --check) check ;;
  -h|--help|"") sed -n '2,32p' "$0"; [[ -n "${1:-}" ]] ;;
  *)
    [[ $# -eq 3 ]] || { echo "usage: $0 --check | <sim udid> <Monaco.app> <out dir>" >&2; exit 2; }
    capture "$@"
    ;;
esac
