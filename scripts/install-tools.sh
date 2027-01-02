#!/usr/bin/env bash
# Installs the pinned golangci-lint, sqlc and atlas into .bin/ at the repo root.
# atlas is the community build: from v0.38 the official build puts `atlas migrate lint` behind a login.
# To move a version, change it here with its four checksums.
set -euo pipefail

golangci_version=2.16.0
sqlc_version=1.32.0
atlas_version=1.3.0

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dest="$root/.bin"

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64)
    platform=darwin-arm64
    golangci_sha=8f3104e0d219eab74e020263cc3b7a19f5b8868bbf4778ccce2eaaa86bfe5bcf
    sqlc_sha=24aaddc2fc89f51d041d124b2a11941b88b66ddec31360d616b2b8112c1f2f88
    atlas_sha=4e5ffdc10b2b4fd3a06074aba72848150907d5316cacad7b19bae6c6ae3db991
    ;;
  Darwin-x86_64)
    platform=darwin-amd64
    golangci_sha=7710ab59de86192b35ec8426689c2f872a76ee4bd9bb32d1b5250a46bcdbe073
    sqlc_sha=55161761d83de672a0ab072073c0957747dcc17ed69d6e9f696ab2c42a93d597
    atlas_sha=650981a024301775ec964e5134e2d5712b7ef1b25fec4b2ec54bad762b4bdf6f
    ;;
  Linux-x86_64)
    platform=linux-amd64
    golangci_sha=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
    sqlc_sha=5e7d5d0b13627b92b57f742a7ffeec3bcbf55ffbd99d7df3b70db4a38546fd91
    atlas_sha=10d7913e3dce43ab99b8d71534a4cbadaf11a16dc293adf3b91d10e83a0ac70b
    ;;
  Linux-aarch64)
    platform=linux-arm64
    golangci_sha=528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066
    sqlc_sha=ee7d51e5c61fe5dc8a55d86b783c5bc4a9a9f6537c0222380221fb9c51825c5b
    atlas_sha=082188c57a53439596a3ee52173b12e785aa83ec718505674e2052db0fec0c4c
    ;;
  *) echo "error: no pinned tools for $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$dest"

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi | awk '{print $1}'
}

fetch() {
  local name="$1" url="$2" want="$3" have
  curl -sSfL --retry 3 --retry-delay 2 -o "$tmp/$name.download" "$url"
  have="$(sha256 "$tmp/$name.download")"
  if [[ "$have" != "$want" ]]; then
    echo "error: $name checksum mismatch (got $have, want $want)" >&2
    exit 1
  fi
}

if [[ "$("$dest/golangci-lint" version --short 2>/dev/null)" != "$golangci_version" ]]; then
  fetch golangci-lint "https://github.com/golangci/golangci-lint/releases/download/v${golangci_version}/golangci-lint-${golangci_version}-${platform}.tar.gz" "$golangci_sha"
  tar -xzf "$tmp/golangci-lint.download" -C "$tmp" --strip-components 1
  install -m 0755 "$tmp/golangci-lint" "$dest/golangci-lint"
fi

if [[ "$("$dest/sqlc" version 2>/dev/null)" != "v$sqlc_version" ]]; then
  fetch sqlc "https://github.com/sqlc-dev/sqlc/releases/download/v${sqlc_version}/sqlc_${sqlc_version}_${platform/-/_}.tar.gz" "$sqlc_sha"
  tar -xzf "$tmp/sqlc.download" -C "$tmp" sqlc
  install -m 0755 "$tmp/sqlc" "$dest/sqlc"
fi

if [[ "$("$dest/atlas" version 2>/dev/null | head -1)" != *"v$atlas_version"* ]]; then
  fetch atlas "https://release.ariga.io/atlas/atlas-community-${platform}-v${atlas_version}" "$atlas_sha"
  install -m 0755 "$tmp/atlas.download" "$dest/atlas"
fi

"$dest/golangci-lint" version
echo "sqlc $("$dest/sqlc" version)"
"$dest/atlas" version | head -1
