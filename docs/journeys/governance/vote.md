---
id: governance/vote
title: Vote on a proposal
version: 11
milestone: M13
requires: [auth/sign-in]
actors: [A, B]
flows: [10]
xcuitest: [apps/mobile/MonacoUITests/Journeys/GovernanceVoteJourney.swift, apps/mobile/MonacoUITests/Journeys/GovernanceVoteJourneyUITests.swift]
---

# Vote on a proposal

Two members of a cabal vote on a buy that a third member proposed. A picks and holds from Home, changes the ballot, and B takes a first ballot back with Undo before the vote that settles it. The rules are [Proposals](../../architecture/proposals.md).

A vote is a pick, then a 0.6 s hold: a short tap casts nothing. Until a member votes they see how many voted, never the yes and no counts, and neither side is highlighted before a pick. The vote that reaches the threshold marks the proposal Passed on the spot, with no Undo and no Change. Before settlement an ordinary first ballot on the Proposal screen opens a sheet that asks why. The toast with Undo shows once that sheet closes, and the dock then shows both counts with Change. A change opens no sheet and toasts "Changed to No." with no Undo. Nobody sees who voted which way on an open proposal; a cabal can turn on "Show who voted what after a vote closes" and then its closed proposals show the faces under each count. The push permission sheet "Hear how votes end?" follows the first vote's toast once per install.

The format of this doc is in [App journeys](../README.md).

Frames: `docs/design/v5/screens/04-proposal-dark.png`, `docs/design/v5/screens/04b-hold-2-holding.png`, `docs/design/v5/screens/12-toast.png` and `docs/design/v5/screens/19-permission-sheet.png`.

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Actors A and B have each signed in once (`auth/sign-in`), and their `privy_user_id` is in `apps/mobile/qa/journeys/accounts.tsv` |
| P2 | The dev database is migrated (`just migrate db`). `scripts/qa/journey.py run` starts the backend with `just run backend`, which also builds `bin/monacoctl` |
| P3 | `apps/mobile/qa/journeys/governance/vote.setup.sh` ran right before the scenario. It marks A and B as done with onboarding and sets their display names to the `name` column of `accounts.tsv`. It closes every open proposal A or B can vote on. A new dev user, "QA host", creates the cabal `QA vote {QA.run} <scenario>`, A and B join it, and QA host proposes a $5.00 buy with the reason `QA vote {QA.run}`, so 2 yes of 3 voters pass it ("Majority"). For S3 it also adds a closed proposal with the reason `QA closed {QA.run}`. For S4 it makes two cabals, one with "Show who voted what" on and one with it off, each with a passed proposal that QA host and A voted Yes on and B voted No on. It hands the test `cabalName`, `proposalID` and, for S3, `closedProposalID`, and for S4 `closedProposalID` (rule on) and `offProposalID` (rule off) |
| P4 | Each run reinstalls the app, so A's first vote in S1.4 is this install's first vote |

The setup seeds the proposal, so this journey does not depend on the propose screens. The setup snapshots each cabal's `show_sides` rule onto the proposal's `sides_after_close`, as proposal create does.

## Scenarios

### S1 Vote from Home and the proposal screen

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S1.1 | A | tap | the Home tab | | "Your vote" shows the proposal with `home-vote-yes-<proposalID>` and `home-vote-no-<proposalID>` within 15 s. They read "Yes" and "No" with no count, and neither is highlighted |
| S1.2 | A | tap | the card's row (`home-vote-open-<proposalID>`) | | The Proposal screen shows `proposal-crest-line` (the asker's first name and the cabal), `proposal-facts` (the setup's proposal is priced, so it reads the estimate and "of treasury"), the reason "QA vote {QA.run}", `proposal-vote-status` reading "0 of 3 voted" and " left", `proposal-vote-yes` and `proposal-vote-no` with no count, and `proposal-remind` "Remind me at close" within 15 s |
| S1.3 | A | tap | `proposal-vote-yes`, and let go before 0.6 s | | Nothing is cast: after 2 s no toast shows, `voted-sheet` does not exist, and `proposal-vote-yes` is still on screen |
| S1.4 | A | tap, then hold | `proposal-vote-yes`, then `voted-sheet-skip` | | Within 10 s `voted-sheet-title` reads "You voted yes", and no toast shows while that sheet is up. After "Skip", the toast reads "Voted Yes. 1st of 3." with "Undo", `proposal-voted` reads "You voted Yes. 1 yes, 0 no.", the status line reads "1 of 3 voted", and `proposal-remind` is gone. While the toast shows, `push-pre-prompt` does not. A leaves the toast alone. Within 10 s of the toast closing `push-pre-prompt` shows "Hear how votes end?", and "Not now" dismisses it. This step never taps Undo |
| S1.5 | A | tap, then pick and hold | `proposal-change-vote` "Change", then `proposal-vote-no`, then Change and `proposal-vote-yes` | | After the first change `proposal-voted` reads "You voted No. 0 yes, 1 no." within 10 s, the toast reads "Changed to No." with no `monaco-toast-action`, `voted-sheet` does not exist, and `proposal-change-vote` shows again. After the second it reads "You voted Yes. 1 yes, 0 no." and "Changed to Yes." with no Undo. The permission sheet does not show again |
| S1.6 | B | open the cabal, then tap | the Cabals tab, then the cabal named `{cabalName}`, then `cabal-open-proposal-open-<proposalID>` | | The status line reads "1 of 3 voted" and " left" within 15 s, and `proposal-vote-yes` and `proposal-vote-no` show no count, because B has not voted. There is no votes list with names: `proposal-votes-see-all` does not exist |
| S1.7 | B | pick and hold, then tap | `proposal-vote-no`, then `voted-sheet-skip`, then the toast's "Undo" while it shows | | Within 10 s `voted-sheet-title` reads "You voted no". After "Skip", `proposal-voted` reads "You voted No. 1 yes, 1 no." and the toast reads "Voted No. 2nd of 3." with "Undo". After Undo, within 10 s the toast reads "Vote undone.", the status line reads "1 of 3 voted", `proposal-vote-yes` and `proposal-vote-no` show no count again, and `proposal-change-vote` does not exist. No permission sheet shows |
| S1.8 | B | pick and hold | `proposal-vote-yes` | | Within 10 s the toast reads "Voted Yes. Passed 2–0." with no `monaco-toast-action` and no `voted-sheet`, and the closed result card (`proposal-result`) shows "Passed" with `proposal-result-tally` reading "2 of 3 voted". The vote buttons are gone: `proposal-vote-yes` and `proposal-change-vote` do not exist. `monaco-toast-banner` reads "Your vote decided it." (the spoken words for the seal glyph) |
| S1.9 | A | relaunch, then tap | the Home tab | | Within 15 s "Your vote" no longer offers the proposal for a vote (`home-vote-yes-<proposalID>` does not exist). If Home still shows it, opening it shows no `proposal-change-vote` |

### S2 Vote from the cabal page

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S2.1 | A | open the cabal | the Cabals tab, then the cabal named `{cabalName}` | | `cabal-header-name` reads `{cabalName}` and `cabal-open-proposal-<proposalID>` is the vote card above the tabs and shows `cabal-open-proposal-yes-<proposalID>` within 15 s |
| S2.2 | A | tap | `cabal-open-proposal-open-<proposalID>`, the card's header | | The Proposal screen shows `proposal-crest-line` within 15 s |
| S2.3 | A | pick and hold | `proposal-vote-yes`, then `voted-sheet-skip` | | `voted-sheet-title` reads "You voted yes" within 10 s. After "Skip" the toast reads "Voted Yes." with "Undo", and `proposal-change-vote` shows |

### S3 All proposals

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S3.1 | A | tap, then tap | the Home tab, then "All proposals" in the "Your vote" header | | "All proposals" opens within 15 s |
| S3.2 | A | tap | the Closed segment (`proposals-segment-closed`) | | The open proposal shows under Open, and `proposal-row-<closedProposalID>` shows under Closed with "Expired" or "Failed", both within 15 s |

### S4 Sides after close

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S4.1 | A | open | the rule-on cabal's closed proposal from All proposals, Closed (`proposal-row-<closedProposalID>`) | | Within 15 s `proposal-result-tally` reads "✓ 2" and "1 ✕", and `proposal-sides` names "you" and QA host under Yes and B under No |
| S4.2 | A | open | the rule-off cabal's closed proposal (`proposal-row-<offProposalID>`) | | The closed result shows the counts and `proposal-sides` does not exist |

## Ground truth

`apps/mobile/qa/journeys/governance/vote.truth.sh` reads the hand-off. After S1, A's and B's ballots on `proposalID` are `yes`, the proposal has two ballot rows (A's change moved one ballot and B's undone No left none) and is no longer `open`. After S4, nothing changed.

## Known failures on staging

- S4.1 and S4.2 depend on #6433's `show_sides` rule and #6506's closed result card, which the setup seeds through `cabals.show_sides`.
- S2.1 finds a member's cabal by the `cabals-tile-<id>` icon and its label, not the `cabals-grid-<id>` identifier the ticket names, which the app does not set; `openCabal(named:)` falls back to the cabal search when no tile matches.
- S3.1 and S4 back out of any pushed screen before they tap the Home tab: S2 ends on the Proposal screen, which hides the tab bar, and the same actor keeps that screen open into S3.
- S1.6 opens the proposal from B's cabal page, not Home, because Home hides "Your vote" unless the member's portfolio is invested and B's QA account nets to zero (#8281; the Home gate is #8286).

## Not covered

- The Proposal screen refreshing while it is open when B votes. The test signs A out while B acts and signs A in again after, so A never has the screen open while B votes. S1.9 checks the result after a relaunch. The gap is listed under Known failures with #612.
- The paused-cabal caption and the trade that runs after the vote passes. `trading/execute` covers the trade.
- A vote refused because the proposal closed or the member is not a voter. The flow layer covers those outcomes (flow 10).
- Undo after the window closes, and Undo on a changed ballot (flow layer; Q32).
