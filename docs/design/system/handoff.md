# Handoff: the new layouts in the iPhone app

Branch `logan/feat/new-layouts`. Paths are relative to the repo root unless they start with a short folder named below.

- `G/` is `apps/mobile/Monaco/Features/Groups/`
- `P/` is `apps/mobile/Monaco/Features/Proposals/`
- `H/` is `apps/mobile/Monaco/Features/Home/`
- `D/` is `apps/mobile/Monaco/Design/`
- `C/` is `packages/mobile-core/Sources/MonacoCore/`
- `T/` is `apps/mobile/MonacoTests/`

## Start here

- The app builds again. Step 4 is done on `logan/feat/layouts-cabal`. Step 5, the proposal, is done on `logan/feat/layouts-proposal`. Step 6, propose a trade, is done on `logan/feat/layouts-propose`. Step 7, cabals, leaderboard and joining, is done on `logan/feat/layouts-cabals-tab`.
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

| Step | State | Commit |
| --- | --- | --- |
| 1. Lighter carved boxes | Done | `d8da61967` |
| 2. Four tabs and the green plus | Done | `36d1e9363` |
| 3. Home | Done | `fcc87cd5a` |
| 4. A cabal | Done | `logan/feat/layouts-cabal` |
| 5. The proposal | Done | `logan/feat/layouts-proposal` |
| 6. Propose a trade | Done | `logan/feat/layouts-propose` |
| 7. Cabals, leaderboard, joining | Done | `logan/feat/layouts-cabals-tab` |
| 9. Profiles | Done | `logan/feat/layouts-profile` |
| 11. Money | Done | `logan/feat/layouts-money` |

**Step 1.** App built. MonacoContrastTests passed, 20 of 20. Looked at on the simulator. Commit check passed.

**Step 2.** App built. 108 of 108 tests passed in 10 suites, and HomeSidesTests passed. Looked at. Commit check passed.

**Step 3.** App built. 65 of 65 app tests passed in 11 suites. 102 of 102 core tests passed for the areas touched. `scripts/qa/screens.sh --check` passed. Commit check passed. Looked at.

**Step 4.** App built. 396 of 396 app tests passed in 62 suites that touch the cabal, votes, Home and navigation. 3829 core tests passed. `tokens.py --check` and `scripts/qa/screens.sh --check` passed. Every cabal frame was looked at beside its drawing, with Large Text and Reduce Motion, plus Home, Pending votes, Leaderboard, Profile and another person's profile. The ··· menu was not opened on the simulator.

**Never run for any step:** the full `just test mobile`, `just build mobile`, the full MonacoTests, and the UI journeys.

## What the step 4 commit contains

- `C/Cabals/CabalTab.swift`: the tabs are `portfolio`, `chat`, `about`. Portfolio is the default. A read-only cabal has no chat.
- `C/Cabals/CabalSetup.swift` replaces `CabalEmptyGate`. It has the four steps, which are done, which is current, `hasMoney` and `isAlone`. It returns nil as soon as any proposal exists. `CabalEmptyModel` is in the same file and gained `isSettled`, which turns true even when its read fails.
- `C/Proposals/CabalTradeRow.swift`: one row of the Trades list from a closed proposal. It returns nil for rule changes and open proposals.
- `CabalRulesRows.facts(cabal)`: To pass, Votes stay open, Who votes, Started.
- `CabalMemberCopy`: the viewer's name is "You". `roleWord(row)` gives Creator, Admin or nil. `seeAll` reads "View all N".
- `CabalMembersModel.previewCount` is 4.
- `CabalTreasuryRows`: the label is "Holdings", and a position says "38 shares" with no average cost. The holding page still shows the average.
- `D/MonacoDome.swift`: a round icon dome and `.monacoResultBadge(isDone:)`, the small tick or cross on a stock mark.
- `D/MonacoStepList.swift`: the numbered setup steps with the joining line.
- `D/MonacoFigure.swift`: the large money figure with dim cents, its change line and its skeleton.
- `D/MonacoPerformanceChart.swift`: the chart with range chips, loading, failed and short-history states.
- `H/HomeChartSlot.swift` and `H/HomeFigureSlot.swift` now use those two. **Look at Home again**, since this was not rendered.
- `D/MonacoUnderlineTabs.swift`: equal-width tabs, 46 high, with a centred 44 by 3 bar. If the labels do not fit, the row scrolls. This changes Leaderboard, Profile, another person's profile and Pending votes too, so look at those.
- New tokens in `designs/tokens.json`: `banner` 170, `bannerTall` 300, `tab` 46, `crest` 72. Check that `MonacoTheme.Size` exposes them.

## Step 4, remaining work

Target frames: portfolio, chatcards, cabalabout, members, cabalmenu, invite, empty3. Find them as `frames/inside-a-cabal-<id>.html`.

### Files that do not compile now

- `G/CabalTabs.swift`: drop the `count:` argument and `hostsChat`. Map the sections as listed below.
- `G/CabalScreen.swift`, `G/CabalInviteSheet.swift` (`.rules` becomes `.about`), `G/CreateGroupView.swift` and `Features/Deposit/GroupCashView.swift` (`.treasury` becomes `.portfolio`).
- `Features/Debug/GroupDetailSampleHarness.swift`: move its routes to the new tabs.
- `G/CabalSlots/CabalEmptySlot.swift`, `CabalHeaderSlot.swift`, `CabalPotSlot.swift` and `CabalActionsSlot.swift`: they use copy that is gone.
- `G/CabalTreasuryTab.swift`, `G/CabalMembersTab.swift`, `G/CabalVotersTab.swift` and `G/MembersView.swift`: same reason.
- `T/CabalScreenOrderTests.swift` and the other tests listed at the end of this step.

There may be more. This list comes from a text search, not from a compiler.

### Screen, tabs and navigation

- Page sections in order: `CabalHeaderSlot`, `CabalClosedSlot`, `CabalPauseSlot`, `CabalJoinSlot`, `CabalTabs`.
- Portfolio tab in order: setup steps when empty, treasury figure and chart, the viewer's stake, open proposals, holdings, trades, starters. Starters show only when the cabal has money and no proposals.
- About tab in order: members, rules.
- Push messages keep opening Chat.
- `AppNavigator.closeCabal` must match a `CabalRoute` with any tab. The default tab changed and pushes open Chat, so matching only the default would leave the page open.
- The bottom tab bar shows on Portfolio and About. It hides in Chat and on the tall empty page. Use `.monacoTabBarHidden(...)`.

### Header (`G/CabalSlots/CabalHeaderSlot.swift`, `D/CabalCover.swift`)

- The cover runs edge to edge and is 170 high, including the status bar. Extend it upward with negative top padding equal to the bar height. The navigation bar is already transparent.
- A dark fade sits at the top, from `rgba(9,7,4,.6)` to clear at 60%. Put it in `D/` as a new cover style. Gradients are banned in screens.
- The crest is 72 with corner radius 20 and a 4 point ring in the page colour. It overlaps the cover by 48.
- Then the name, then "8 members" with id `cabal-member-count`.
- Remove the row of faces and names, and the unused `CabalHeaderCopy` functions it needed. Their tests are already gone.
- Keep the creator's photo picker and remove action on the cover. Keep the preference that drives the folded title.
- No Propose button on the cover.

### Top menu (`G/CabalMoreMenu.swift`, `G/CabalScreen.swift`)

- Only the three-dot button stays in the toolbar. Share moves into the menu.
- Items in order: Invite friends, Edit rules, edit, share, treasury, report, leave in red. Invite is hidden in a read-only cabal.
- Edit rules, here and on About, pushes a new page that shows the whole existing `CabalRulesTab`, including its toggle and footer.

### Treasury figure and chart (`G/CabalSlots/CabalPotSlot.swift`, `G/CabalValueChart.swift`)

- Use `MonacoFigure` with the title "Treasury", `MonacoFigureChange` and `MonacoPerformanceChart` with `plot: .nav`. The ranges are `LeaderboardRange.figurePeriods`.
- The change line reads like "+$900.00 · 4.7%". The percent is `curve.change(.nav)`, which matches the leaderboard. The dollar amount is `curve.change(.pnl)`. Show the dollars only when both move the same way.
- The chart runs edge to edge. Keep the quiet "No positions yet" chart when nothing is held.
- `MonacoPerformanceChart` keeps the scrub point private. To change the line while scrubbing, pass the selection in as a binding.
- Delete what becomes unused: `CabalPotBand`, `CabalSliceBand`, `CabalMoveReader`, `CabalTreasuryActions`, and the shared one-month chart model. Keep `CabalPotModelHost`, which propose and group cash use.
- `G/CabalTreasuryHistoryView.swift` loses its chart and keeps the activity list.

### The viewer's stake (`G/CabalSlots/CabalActionsSlot.swift`)

- One `MonacoCard`: own avatar 44, "$7,000", "35% yours", a small glass Cash out and a small green Fund.
- Cash out shows only with a share above zero, and stays while a cabal is closing down. Fund hides when the account is restricted or the cabal is read-only.
- Keep the ids `cabal-action-fund`, `cabal-treasury-cash-out`, `cabal-share-value`, `cabal-actions-failed` and `cabal-actions-retry`. Keep `.monacoPrivate()` and the loading and failure behaviour.

### Open proposals (`G/CabalSlots/CabalProposalsSlot.swift`)

- Make `HomeVoteRow` in `H/HomePendingVotesSlot.swift` shared and use it here. Map each `ProposalSummary` to `HomePendingVote`.
- The button says Vote when the viewer can vote and has not. Otherwise show a chevron.
- Show no totals. Leave `HomeVoteCard` alone, since chat and the feed use it.

### Holdings and trades

- Holdings: a "Holdings" header and plain rows on the page with no card. Cash is the last row: credit card icon, "Cash", "Ready to use", the amount.
- The bot row and interest information sit behind launch flags that are off. Keep them behind the flags.
- Trades is a new slot. Use `ProposalListModel(cabalID:filter: .closed, repository:hints:)`, map with `CabalTradeRow`, and show the first five.
- Each trade has a 44 stock mark with `.monacoResultBadge(isDone:)` and opens the proposal. "See all" opens `CabalTreasuryHistoryRoute`.
- Refresh it with the page and on hints, in the same way as the open list.

### About

- Members header with "Invite ›" as text. `MonacoSectionHeader` only has a small button style for its trailing action, so add a text link option.
- Four rows, a chevron, no share percent, and "Creator" under the creator only. Then "View all N ›" opens `MembersRoute`.
- The crown marks the creator. This replaces the crown for the best caller of the month. Change `CabalMemberPhoto` in `G/CabalMemberRow.swift` to use `role == .creator` and the label "Creator".
- Rules header with "Edit ›", then one box built from `CabalRulesRows.facts` and `MonacoKeyRows` or `ReceiptLine`.

### Members page (`G/MembersView.swift`)

- Keep its groups, voting records, shares, join requests and footer. Add the invite button at top right (`person.badge.plus`). Hide the bottom tab bar.
- Move the actions in `G/CabalVotersTab.swift` (propose a voter, an admin, a new creator) onto these rows. Only then delete that file, or the feature is lost.
- Replace `CabalMemberCopy.inviteTo`, which is gone.

### Empty cabal (`G/CabalSlots/CabalEmptySlot.swift`)

- Use `MonacoStepList` with `CabalSetup`. The current step gets a small green Invite, Fund or Propose button. Propose needs `me.canPropose`.
- With no money, on Portfolio: a cover 300 high that fades out from 62%, with the name centred and large, overlapping it by 44.
- Hide the tab row on that page only when the viewer is alone. Keep the three-dot menu.
- While the closed-proposal read is not settled and there are no open proposals, keep the header as a skeleton. This avoids a jump from one layout to the other. `isSettled` exists for this.

### Chat and invite

- Compare the chat with the chatcards frame. Hide vote and poll totals in `G/ChatProposalCard.swift` and the poll rows until the viewer has voted.
- The invite sheet keeps the existing link. Do not build codes.
- `G/PublicCabalView.swift` and `G/CabalInfoView.swift` stay as they are.

### Samples, twins, docs and tests

- Samples: `GroupDetailSampleHarness` and `scripts/qa/sample-screens.txt`. Add a fresh cabal with no money and one member. The existing `fEmpty` has $600 and three members.
- HTML twins: add underlined tabs, setup steps, the dome, the result badge and the cover with crest to `designs/system/more_parts.py` and `more.css`. Run `bash designs/build.sh`, then copy `designs/system/system.html` over `docs/design/system/system.html`.
- App gallery: add the new parts in `D/Gallery/`. `GalleryControlsPage.swift` still uses the old tab names.
- Docs: the cabal section of `docs/screens.md`, and `docs/journeys/cabals/pot.md`, which still names `CabalEmptyGate`. Three setup scripts in `apps/mobile/qa/journeys` mention it in comments.
- App tests to update, in `T/`: CabalScreenOrderTests, CabalComingSlotsTests, ScreenMapOrderTests, CabalHeaderTapsTests, CabalSliceBandTests, CabalTreasurySlotTests, CabalActionsRetryTests, CabalScreenLoadTests, CreatedCabalHeaderTests, ChartSkeletonHeightTests, MoneyFlowRedesignTests, TaskOnEmptyViewRuleTests, MonacoControlsTests, DesignLayoutTests, CabalProposalsRefreshTests.
- `ChartSkeletonHeightTests` waits for the id `home-portfolio-short`. That id is now `home-portfolio-chart-short`. Either change the test or keep the old id.
- `MonacoControlsTests` has a test that the selected bar is as wide as its label. The bar is now always 44 wide.
- Core tests: AppNavigatorTests, PushRouterTests, EditCabalCopyTests and PrivateDataMaskTests, plus the lint allowlist for money text. Add tests for `CabalTradeRow` and `CabalRulesRows.facts`. Neither has one.
- Commit as `feat(mobile): ...` for the cabal once it is built, tested and looked at.

## Step 10, done: the feed and its posts

The Feed and Post parts of `docs/screens.md` describe every state. Later steps can reuse these parts:

- `PostActionRow` is the heart, reply and share row, for a post or a reply. Other emoji show as chips under it.
- `PeekOverlay` with `peekOnHold` lifts a row with reactions above it and a menu under it. Present it in a clear `fullScreenCover` and run the chosen action after the cover has closed.
- `FeedTradeBox` is the trade on a post. `ProposalHero` draws its own copy of the same box; one shared part should replace both.
- `FeedPeople` with `FeedPeopleModel` is "Follow a few people".

## Step 5, done: the proposal

`docs/screens.md` describes every state. Later steps can reuse these parts:

- `ProposalSummary.shownTally` is nil until the viewer has voted or the vote has closed. `VoteTallyBar`, `VoteTallyEnds`, `VoteHoldButton` and `VoteCard` take optional counts, so pass it straight through. Never pass `tally.yes` to a shared part for an open vote.
- `ProposalVoteCopy.turnoutLine` gives "5 of 8 voted · 4h left".
- `VotedSheet` is the sheet after a vote. It needs a `CastVote` (the side, and what to announce once the sheet closes) and a `CommentsModel`.
- `CommentRow` and `CommentThreadView` draw every reply list. `showsHeader: false` drops the title.
- `MonacoFaceStack` takes a `size` and `maxFaces`. `MonacoMomentBackdrop` is the glow behind a full-screen moment.

## Step 11, done: money

`docs/screens.md` describes every state. Later steps can reuse these parts:

- `MoneyFailure` is the full page for money that did not move: what happened, where the money is now, Try again and Get help. Fund, Withdraw and Cash out share it.
- `MonacoDome(isStop:)` and `.monacoStop` are the red mark and the red button. They use the `stop` material already in the tokens.
- Fund, Withdraw and Cash out all sit on `AmountKeypadScreen`. Cash out has no review page now. The facts it showed sit behind the (i) button.
- `AccountActivityRow` gives a History row its title, second line and date column. `ReceiptContent.shareText` is the text that Share receipt sends.

The API has no fee, card digits or wallet address on a receipt, and does not say whether a deposit came by card. Those are left out.

## Step 12, done: sign-up

`docs/screens.md` describes every state. Later steps can reuse these parts:

- `MonacoAskPage` is a page that asks one question: `MonacoAskTitle`, the content, and a dock over `MonacoDockFade`. `MonacoAskNote` is the line under a title.
- `monacoLargeField` is the 56 pt carved pill with a 20 pt font. `monacoWell` is the carved box with the orange ring when focused and the red one when wrong. `MonacoClearButton` empties a field.
- `PhoneNumberField` and `DialCountry` are the country menu and number. Sign-in and the add-number step share them.
- The type roles `ask`, `input` and `code` are in `designs/tokens.json`.

## Step 6, done: propose a trade

`docs/screens.md` describes every state. Later steps can reuse these parts:

- `AmountKeypadScreen` has two forms. Without a `source` it draws the leading form (the close round at the left, the amount large at the left). With a `source` it draws the centred form that the money screens use.
- `MonacoSlideToSend` runs its action once the dome passes 85% of the track. A UI test must drag it with `slideToSend()`, because a tap does not send.
- `.proposeChooser(isPresented:cabalID:)` opens the flow for a known cabal. `ProposeCabalSheet` picks a cabal first.

## Step 8, done: Markets and a stock

`docs/screens.md` describes every state. Later steps can reuse these parts:

- `MarketsTileRail` is a titled rail of stock tiles. `MarketsWatchRow` is the 68 pt stock row, and `MarketsRowFrame` is its frame for people and cabals.
- `MonacoSparkline` now draws a small ribbon everywhere it is used.
- `MonacoSearchField` is 50 tall with a round clear button, as in the system page.
- `AssetDiscussionModel` reads the posts about one stock and the trades that put faces on its chart.

## After step 5

- Run `just test mobile`, `just build mobile`, the full MonacoTests and `scripts/qa/screens.sh --check`.
- One independent review, plus one pass that only looks for things to delete. Report added lines and file count before and after.
- Report to Logan in short plain words: what each screen does, where it differs from the drawing and why, what the API could not supply, checks with results, screenshots, and what was not tested. No time estimates.

## What the API cannot supply

- Writing a feed post, polls in the feed, reposts, and reply counts, reposts or share on a single reply.
- A cabal description. The header shows only the name and member count.
- The viewer's own share of each stock. Home's stock list shows what the viewer's cabals hold in total, under "Held by your cabals".
- Invite codes. The app has links only.
- A company description, usual-day volume, revenue, profit, price to earnings, dividend, next earnings, analysts and company facts. About leaves them out.
- Moves over a week. Markets says "Big movers today".
- How often a person posted about a stock. Search shows the handle.

## Differences from the drawings so far, for the report

- Home keeps the 3M and 6M ranges, which the app already had.
- Home keeps its board and chats toggle for new users.
- A first-time user with cash keeps Deposit and Withdraw.
- The leaderboard, feed preview and cash row moved off Home. They are still reachable elsewhere.
- Tapping the current tab again no longer scrolls to the top. That came from the system tab bar.

## Looked at, and not

- **Looked at:** the carved boxes. The tab bar, plus button, a pushed page, the feed and the controls gallery. Home with data, its cabals and stocks, loading, large text and a loss.
- **Looked at once, not opened after its last change:** Home for a new user, after Deposit became a quiet button.
- **Looked at in step 4:** every cabal tab and state, Home, Pending votes, Leaderboard, Profile and another person's profile.
- **Looked at in step 5:** every proposal state, with Large Text and Reduce Motion, and Home, Cabal, Leaderboard, Profile and Pending votes in Inter.
- **Looked at in step 8:** every Markets, search and stock page state, with Large Text and Reduce Motion.
- **Not looked at:** the cabal ··· menu open.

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
- Sample screens start with launch arguments, for example `-MonacoGroupDetailSample fTreasury`. The list is in `scripts/qa/sample-screens.txt`.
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
- Step 4 also breaks chat `chat-tab-hidden`, demo `chat-tab-unlabelled`, governance `voter-told-only-voters` and cabals `members-footer-renamed`.
