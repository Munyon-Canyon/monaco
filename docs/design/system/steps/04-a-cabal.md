# Step 4: A cabal

The short folder names, such as `G/`, are listed in [handoff.md](../handoff.md).

- **Screens:** `portfolio` `chatcards` `cabalabout` `members` `cabalmenu` `invite` `rules` `empty3`
- **State:** Done.
- **Checked:** App built. 396 of 396 app tests passed in 62 suites that touch the cabal, votes, Home and navigation. 3829 core tests passed. `tokens.py --check` and `scripts/qa/screens.sh --check` passed. Every cabal frame was looked at beside its drawing, with Large Text and Reduce Motion, plus Home, Pending votes, Leaderboard, Profile and another person's profile. The ··· menu was not opened on the simulator.
- **Looked at:** every cabal tab and state, Home, Pending votes, Leaderboard, Profile and another person's profile.
- **Not looked at:** the cabal ··· menu open.

## What the commit contains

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

## The brief it was built from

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

- Samples: `GroupDetailSampleHarness` and `scripts/qa/sample-screens/`. Add a fresh cabal with no money and one member. The existing `fEmpty` has $600 and three members.
- HTML twins: add underlined tabs, setup steps, the dome, the result badge and the cover with crest to `designs/system/more_parts.py` and `more.css`. Run `bash designs/build.sh` to look at them.
- App gallery: add the new parts in `D/Gallery/`. `GalleryControlsPage.swift` still uses the old tab names.
- Docs: `docs/screens/cabal.md`, and `docs/journeys/cabals/pot.md`, which still names `CabalEmptyGate`. Three setup scripts in `apps/mobile/qa/journeys` mention it in comments.
- App tests to update, in `T/`: CabalScreenOrderTests, CabalComingSlotsTests, ScreenMapOrderTests, CabalHeaderTapsTests, CabalSliceBandTests, CabalTreasurySlotTests, CabalActionsRetryTests, CabalScreenLoadTests, CreatedCabalHeaderTests, ChartSkeletonHeightTests, MoneyFlowRedesignTests, TaskOnEmptyViewRuleTests, MonacoControlsTests, DesignLayoutTests, CabalProposalsRefreshTests.
- `ChartSkeletonHeightTests` waits for the id `home-portfolio-short`. That id is now `home-portfolio-chart-short`. Either change the test or keep the old id.
- `MonacoControlsTests` has a test that the selected bar is as wide as its label. The bar is now always 44 wide.
- Core tests: AppNavigatorTests, PushRouterTests, EditCabalCopyTests and PrivateDataMaskTests, plus the lint allowlist for money text. Add tests for `CabalTradeRow` and `CabalRulesRows.facts`. Neither has one.
- Commit as `feat(mobile): ...` for the cabal once it is built, tested and looked at.

## Journey patches it breaks

chat `chat-tab-hidden`, demo `chat-tab-unlabelled`, governance `voter-told-only-voters` and cabals `members-footer-renamed`.

## Not in the API

- A cabal description. The header shows only the name and member count.
