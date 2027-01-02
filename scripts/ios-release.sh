#!/usr/bin/env bash
# Archive the iOS app and upload it to TestFlight.
# Usage, from the repo root: scripts/ios-release.sh staging|production
# Nothing is decrypted. The app's config is committed in apps/mobile/Config. Signing and upload
# use an App Store Connect API key when one is set up (apps/mobile/TestFlight.md): ASC_KEY_ID and
# ASC_ISSUER_ID exported or in the login keychain (service monaco-asc, accounts key-id and
# issuer-id), and its .p8 at ASC_KEY_PATH or ~/.appstoreconnect/private_keys/AuthKey_<id>.p8.
# Without one, Xcode's signed-in account signs and uploads.
# There is no just recipe: release stays this script.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Set by main. Global so the EXIT trap can see it after main returns.
export_dir=""

usage() {
  echo "usage: scripts/ios-release.sh staging|production" >&2
}

refuse_dirty_tree() {
  if [[ -z "$(git status --porcelain)" ]]; then
    return 0
  fi
  echo "error: dirty tree, refusing to archive:" >&2
  git status --porcelain >&2
  exit 1
}

# An exported value wins over the keychain item of the same account.
asc_value() {
  local name="$1" account="$2"
  if [[ -n "${!name:-}" ]]; then
    printf '%s' "${!name}"
    return 0
  fi
  /usr/bin/security find-generic-password -s monaco-asc -a "$account" -w 2>/dev/null || true
}

# Prints the xcodebuild authentication arguments, one per line, or nothing for Xcode's account.
asc_auth_args() {
  local key_id issuer key_path
  key_id="$(asc_value ASC_KEY_ID key-id)"
  [[ -n "$key_id" ]] || return 0
  issuer="$(asc_value ASC_ISSUER_ID issuer-id)"
  key_path="${ASC_KEY_PATH:-${HOME}/.appstoreconnect/private_keys/AuthKey_${key_id}.p8}"
  if [[ -z "$issuer" || ! -f "$key_path" ]]; then
    echo "error: App Store Connect key ${key_id} needs an issuer id and its .p8 at ${key_path}" >&2
    return 1
  fi
  printf '%s\n' -authenticationKeyPath "$key_path" -authenticationKeyID "$key_id" -authenticationKeyIssuerID "$issuer"
}

refuse_unpushed_head() {
  if [[ -n "$(git branch -r --contains HEAD)" ]]; then
    return 0
  fi
  echo "error: HEAD is not on any remote branch. Push it before releasing." >&2
  git rev-parse HEAD >&2
  exit 1
}

cleanup_export_dir() {
  if [[ -n "${export_dir}" ]]; then
    rm -rf "${export_dir:?}"
    export_dir=""
  fi
}

# Stop before upload when the archived Info.plist does not match this release.
# plutil is a macOS tool invoked by absolute path so the scripts tool manifest,
# which only knows binaries from just install, does not flag it.
check_archived_plist() {
  local plist="$1"
  local want_version="$2"
  local want_env="$3"
  local dump got_version got_env got_url
  dump="$(/usr/bin/plutil -p "$plist")"
  got_version="$(printf '%s\n' "$dump" | awk -F ' => ' '/"CFBundleVersion"/ { gsub(/"/, "", $2); print $2; exit }')"
  got_env="$(printf '%s\n' "$dump" | awk -F ' => ' '/"MONACO_ENVIRONMENT"/ { gsub(/"/, "", $2); print $2; exit }')"
  got_url="$(printf '%s\n' "$dump" | awk -F ' => ' '/"MONACO_API_BASE_URL"/ { gsub(/"/, "", $2); print $2; exit }')"
  if [[ "$got_version" != "$want_version" || "$got_env" != "$want_env" ]]; then
    echo "error: archive Info.plist has CFBundleVersion=${got_version:-missing} MONACO_ENVIRONMENT=${got_env:-missing}, want CFBundleVersion=${want_version} MONACO_ENVIRONMENT=${want_env}" >&2
    return 1
  fi
  if [[ "$got_url" != https://?* ]]; then
    echo "error: archive Info.plist MONACO_API_BASE_URL must be an https:// URL, got ${got_url:-missing}" >&2
    return 1
  fi
  # Without it, TestFlight holds the build at MISSING_EXPORT_COMPLIANCE and no tester gets it.
  if [[ "$(/usr/libexec/PlistBuddy -c 'Print :ITSAppUsesNonExemptEncryption' "$plist" 2>/dev/null)" != false ]]; then
    echo "error: archive Info.plist must set ITSAppUsesNonExemptEncryption to NO" >&2
    return 1
  fi
}

run_xcodebuild() {
  if [[ -x "${repo_root}/.bin/xcsift" ]]; then
    "${repo_root}/scripts/qa/xcode-lock.sh" "$@" 2>&1 | "${repo_root}/.bin/xcsift"
  else
    "${repo_root}/scripts/qa/xcode-lock.sh" "$@"
  fi
}

main() {
  local env_name build_number day archive_dir archive plist tag commit auth a auth_args=()
  cd "$repo_root"

  if [[ $# -ne 1 ]]; then
    usage
    exit 1
  fi
  env_name="$1"
  case "$env_name" in
    staging|production) ;;
    *)
      usage
      exit 1
      ;;
  esac

  [[ "$(uname)" == Darwin ]] || { echo "error: macOS only" >&2; exit 1; }

  refuse_dirty_tree

  refuse_unpushed_head
  auth="$(asc_auth_args)" || exit 1
  while IFS= read -r a; do
    if [[ -n "$a" ]]; then auth_args+=("$a"); fi
  done <<<"$auth"

  if ! build_number="$(git rev-list --count HEAD)"; then
    echo "error: could not count commits for the build number" >&2
    exit 1
  fi
  trap cleanup_export_dir EXIT

  day="$(date +%Y-%m-%d)"
  archive_dir="${HOME}/Library/Developer/Xcode/Archives/${day}"
  mkdir -p "$archive_dir"
  archive="${archive_dir}/Monaco-${env_name}-${build_number}.xcarchive"

  echo "archiving ${archive} (build ${build_number}, ${env_name})"
  run_xcodebuild xcodebuild archive -project apps/mobile/Monaco.xcodeproj -scheme Monaco -configuration Release -destination 'generic/platform=iOS' -archivePath "$archive" "MONACO_ENVIRONMENT=${env_name}" "CURRENT_PROJECT_VERSION=${build_number}" ${auth_args[@]+"${auth_args[@]}"} -allowProvisioningUpdates -skipPackagePluginValidation

  plist="${archive}/Products/Applications/Monaco.app/Info.plist"
  check_archived_plist "$plist" "$build_number" "$env_name"

  export_dir="$(mktemp -d "${TMPDIR:-/tmp}/monaco-ios-export.XXXXXX")"
  echo "uploading ${archive}"
  run_xcodebuild xcodebuild -exportArchive -archivePath "$archive" -exportOptionsPlist apps/mobile/ExportOptions-testflight.plist -exportPath "$export_dir" ${auth_args[@]+"${auth_args[@]}"} -allowProvisioningUpdates

  tag="ios/${env_name}/${build_number}"
  git tag "$tag" HEAD
  git push origin "$tag"
  commit="$(git rev-parse HEAD)"
  printf 'build %s\ncommit %s\ntag %s\n' "$build_number" "$commit" "$tag"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
