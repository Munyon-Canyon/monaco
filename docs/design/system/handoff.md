# Handoff: the new layouts in the iPhone app

Branch `logan/feat/new-layouts`. Paths are relative to the repo root unless they start with a short folder named below.

- `G/` is `apps/mobile/Monaco/Features/Groups/`
- `P/` is `apps/mobile/Monaco/Features/Proposals/`
- `H/` is `apps/mobile/Monaco/Features/Home/`
- `D/` is `apps/mobile/Monaco/Design/`
- `C/` is `packages/mobile-core/Sources/MonacoCore/`
- `T/` is `apps/mobile/MonacoTests/`

## Start here

- The app builds, and steps 1 to 13 are done on `logan/feat/new-layouts`.
- The target is `designs/layouts/`. Build it with `sh designs/build.sh`, or open the built copy in `docs/design/layouts/layouts.html`. Steps 1 to 3 were built from an earlier copy of the same screens.
- Screenshots and my helper scripts are only on the first machine.

Read before coding: [build-plan.md](build-plan.md), `AGENTS.md`, `docs/design/system/README.md`, `docs/architecture/ios.md`, `docs/product.md`. The design system README wins over `docs/design.md` and the ios-screen skill on looks. Their accessibility rules still hold.

## Logan's rules for this work

- Build from the shared Monaco parts. No second library. No colour or size written into a screen. Something used on two screens becomes a shared part.
- When a shared part's look changes, change its HTML twin in `designs/system` in the same commit.
- Show only data the API already gives. Leave the rest out and list it in the report. No backend or API changes.
- Only these screens. No new follows, likes, reposts, direct messages or invite codes. Do not delete features. Product rules and money behaviour stay the same.
- Very little text. No card inside a card. Lists sit on the page. Support Reduce Motion and Dynamic Type.
- No comments in Swift.
- Finish, look at and commit each step before the next. One commit per step. End each message with `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`.
- The brief said not to push, open a PR, merge, install or download without asking first.
- One Xcode or Swift build at a time, under `nice`. Boot the simulator only to look, then shut it down.

## Where each step stands

Each step has its own file in `docs/design/system/steps/`: its screens, its state, what was checked, the parts to reuse, what the API cannot supply and where it differs from the drawings. A screen change edits only its own step, so lanes that work side by side never edit the same page.

**Never run for any step:** the full `just test mobile`, `just build mobile`, the full MonacoTests, and the UI journeys.

## After step 5

- Run `just test mobile`, `just build mobile`, the full MonacoTests and `scripts/qa/screens.sh --check`.
- One independent review, plus one pass that only looks for things to delete. Report added lines and file count before and after.
- Report to Logan in short plain words: what each screen does, where it differs from the drawing and why, what the API could not supply, checks with results, screenshots, and what was not tested. No time estimates.

## Traps

**Builds and tests**
- Use `-testPlan MonacoTests` with `xcodebuild`. Without it the UI test target builds too, and it has an older compile error at `RankingLeaderboardsJourney.swift:127`. So UI test edits have never been compiled.
- Check `pgrep -fl xcodebuild` first and wait if one is running. My build command used `./scripts/qa/xcode-lock.sh xcode xcodebuild`, the flags printed by `./scripts/xcode-cache-args.sh`, `-derivedDataPath .build/DerivedData`, `-parallel-testing-enabled NO` and ad hoc signing (`CODE_SIGN_IDENTITY="-"`, `CODE_SIGNING_REQUIRED=NO`).
- Run chosen app tests with `-only-testing:MonacoTests/<Class>`.
- The core package tests are slow even when filtered. Group the filters into one run.
- New Swift files need no project file edit. The project picks up folders.
- `LoadState` lives in MonacoAPI. A file that matches on its cases needs `import MonacoAPI`.
- The app defaults to the main actor. Constants used by `nonisolated` types need a `nonisolated enum`.
- Missing app config: use the repo setup scripts. If the Privy files are still missing, ask Logan for them. Never print or commit them.

**Simulator**
- Create one simulator for this worktree and always target it by its id. Never commit that id. The commit check looks for it.
- I used an iPhone 17 Pro Max. The frames are 402 wide.
- Sample screens start with launch arguments, for example `-MonacoGroupDetailSample fTreasury`. The list is in `scripts/qa/sample-screens/`.
- `-MonacoSampleScroll` takes the section name without "Slot", in kebab case, for example `home-cabals`. A type name does nothing. It waits one second before it scrolls, so take the screenshot about four seconds after launch.

**Lint and the commit check**
- Run `swift format --in-place` on changed Swift files, then commit. SwiftLint runs in Docker, so Docker must be on.
- The check rejects new Swift comments and any rise in lint counts.
- Not allowed in screens: `Color(hex:)`, `.system(size:)`, gradients, `.padding(.horizontal, MonacoTheme.Space.m)` (use `Space.gutter`), `minHeight` of 36, 60 or 64, `Typo.<role>.weight(`, `@Observable`, `APIClient(`, `JSONDecoder` and `.hints(matching:)`.
- Money text must be masked. The allowlist and PrivateDataMaskTests count it per file, so moving money text between files changes both.
- App copy says "cabal", never "group".

**Design files**
- `designs/` is git-ignored but some files in it are tracked. Use `git add -f` for those.
- Change sizes in `designs/tokens.json`, then run `python3 scripts/design/tokens.py`. It writes `D/MonacoTokens.swift` and `designs/system/tokens.css`. Never edit those by hand.

**Journey tests that need a rewrite**
- These patches in `apps/mobile/qa/journeys` no longer apply after the Home change. Some were stale before it: auth `tab-order-old`, demo `board-header-renamed`, six under `home/dashboard`, deposit `add-money-link-gone`, withdraw `network-chip-no-change`, leaderboards `home-row-trails`.
