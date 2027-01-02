# TestFlight releases

`scripts/ios-release.sh` archives the iOS app and uploads it to TestFlight. Run it from the repo root on macOS. There is no `just` recipe.

The build number is `git rev-list --count HEAD`. It grows along one branch. Checkpoints squash into `main`, so `main` and the next feature branch count from a lower number. A number already uploaded is rejected at upload, and the script then stops before tagging. After a successful upload the script tags that commit `ios/<environment>/<n>` and pushes the tag. If that push fails, push the tag by hand. A rerun is rejected at upload because that build number is already used.

## Prerequisites

- The Apple side, once per app. These are done for `xyz.monacolabs.app`:

  - Team `8Q2V9WHNNT` owns the bundle id `xyz.monacolabs.app` (registered as "Invest with friends"), and the project's `DEVELOPMENT_TEAM` must match it. The App Store Connect API key belongs to the same team.
  - The bundle id has the capabilities `Monaco.entitlements` asks for: Push Notifications, Sign in with Apple and Associated Domains. Without them, automatic signing finds no profile.
  - Two more capabilities are asked for since the notification service extension: Time Sensitive Notifications and Communication Notifications. Add both to the App ID in the developer portal (team `8Q2V9WHNNT`, founder decision Q18) before the first archive that carries them.
  - The app embeds a second target, `MonacoNotificationService` (bundle id `xyz.monacolabs.app.NotificationService`, same team). The archive and `ExportOptions-testflight.plist` need no profile list: automatic signing with `-allowProvisioningUpdates` and the App Store Connect key registers the extension's App ID and profile on the first archive. Its `CFBundleVersion` follows `CURRENT_PROJECT_VERSION`, which `scripts/ios-release.sh` passes for every target, so it matches the app's build number.
  - App Store Connect has an app record for the bundle id ("Monaco - Invest with Friends", app id `6820853661`). The API cannot create one; it is **Apps → + → New App**.
- Xcode, and a clean tree whose `HEAD` is already on a remote branch. The script refuses a dirty tree and a commit no remote branch contains.
- Signing and upload, set up once per Mac. Nothing is decrypted. Pick one:

  - **Xcode's account (simplest).** Xcode → Settings → Accounts → sign in with an Apple ID on team `8Q2V9WHNNT` that has the App Manager role. With no API key set up, the script passes only `-allowProvisioningUpdates`, and Xcode signs and uploads with that account.
  - **An App Store Connect API key** (App Manager role), kept outside the repo and read by name:

    ```bash
    mkdir -p ~/.appstoreconnect/private_keys
    mv ~/Downloads/AuthKey_<KEY_ID>.p8 ~/.appstoreconnect/private_keys/
    security add-generic-password -U -s monaco-asc -a key-id -w <KEY_ID>
    security add-generic-password -U -s monaco-asc -a issuer-id -w <ISSUER_ID>
    ```

    Exported `ASC_KEY_ID`, `ASC_ISSUER_ID` and `ASC_KEY_PATH` win over the keychain and the default path. The script stops before archiving when a key id is set but the issuer id or the `.p8` is missing.

- Before #713's first upload, set App Store Connect → **Monaco** → **App Privacy** to the same answers as `apps/mobile/Monaco/PrivacyInfo.xcprivacy`. Linked data, not used for tracking: name (display name), phone number, email address, contacts, photos (avatars and cabal pictures) and other user content (chat, comments and bios) for app functionality; user ID for app functionality and analytics; other financial info (balances, deposits, and trades) for app functionality; product interaction, device ID (PostHog's anonymous device id) and coarse location (PostHog's geo-IP lookup) for analytics. Not linked, not used for tracking: search history (GIPHY search terms) for app functionality. The app does not track and uses no IDFA. Required-reason APIs: UserDefaults (`CA92.1`) and system boot time (`35F9.1`).
- Third-party SDK manifests: Ably is at 1.4.1 or later because 1.4.0 declared Device ID with tracking on, which contradicted `NSPrivacyTracking=false`. Privy ships no manifest and uses `UserDefaults`, which the app's own manifest already declares with `CA92.1`. Open the archive's privacy report (Product → Archive → Generate Privacy Report) and check that it matches this list before the first upload.
- Review Notes: say that a member can delete their account with less than $0.01 left, and that the app is iPhone only.
- The environment's Privy app and `https` API URL, committed in `apps/mobile/Config/Environments/<Environment>.xcconfig`. Staging has both. Production has neither until it exists, so a production archive stops at the `Info.plist` check below.

## Ship a build

```bash
scripts/ios-release.sh staging
scripts/ios-release.sh production
```

Staging and production of the same commit share one build number (`git rev-list --count HEAD`) and the same bundle id, so the second upload is rejected. Promoting a tested staging commit to production is not supported until that numbering is decided.

The archive is `~/Library/Developer/Xcode/Archives/<YYYY-MM-DD>/Monaco-<environment>-<n>.xcarchive`. Its dSYMs stay on the machine for symbolicating crashes. Before upload, the script checks the archived `Info.plist`: `CFBundleVersion` is the build number, `MONACO_ENVIRONMENT` is `staging` or `production`, and `MONACO_API_BASE_URL` starts with `https://`. A mismatch stops the script before upload.

## Map a build number back to a commit

```bash
git fetch origin tag ios/staging/<n>
git rev-parse ios/staging/<n>
```

Use `ios/production/<n>` for a production build. `<n>` is the TestFlight build number.

## Export compliance

The app only uses standard HTTPS, which is exempt. `apps/mobile/Config/Monaco.xcconfig` sets `ITSAppUsesNonExemptEncryption` to `NO`, so TestFlight asks nothing and the build reaches testers. `scripts/ios-release.sh` refuses an archive without it, because TestFlight would hold that build at `MISSING_EXPORT_COMPLIANCE`.

## Invite testers

1. App Store Connect → **Monaco** → **TestFlight**
2. Select the uploaded build after processing completes
3. **Internal Testing** group → add team members by Apple ID email
4. Share the TestFlight invite link; testers install via the TestFlight app

The backend at the archive's `MONACO_API_BASE_URL` must be reachable over https. Smoke the installed build with [`docs/how-to/demo-checklist.md`](../../docs/how-to/demo-checklist.md).
