#!/bin/sh
# Builds the design system, app and layouts pages from the files in git. Open tabs refresh when version.svg changes.
set -e
cd "$(dirname "$0")"
python3 ../scripts/design/tokens.py
for page in system app layouts; do
  mkdir -p "$page/frames"
  (cd "$page" && python3 make.py)
  for js in "$page"/*.js; do node --check "$js"; done
  node kit/build.mjs "$page/$page.src.html"
  echo "<svg xmlns=\"http://www.w3.org/2000/svg\"><title>$(date +%s)</title></svg>" > "$page/version.svg"
done
