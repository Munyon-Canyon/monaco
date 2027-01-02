---
id: cabals/info-and-members
title: Members and voters on the cabal page
version: 6
milestone: UI v3
requires: [auth/sign-in]
actors: [A]
flows: []
xcuitest: [apps/mobile/MonacoUITests/Journeys/CabalsInfoAndMembersJourney.swift, apps/mobile/MonacoUITests/Journeys/CabalsInfoAndMembersJourneyUITests.swift]
---

# Members and voters on the cabal page

A cabal's creator opens the cabal on About, reads the members, opens the full list and makes the second member a voter by proposal. Per founder decision Q4 the voters change by proposal, so S2 sends the proposal from B's row, A votes Yes on it, and B's row then offers to remove B as a voter. [cabals/edit-rules](edit-rules.md) covers the rules. The spec is [the cabal page](../../screens.md#cabal-screen-cabalroute). The rules are [Cabals](../../architecture/cabals.md#rules).

Frames: `docs/design/v5/screens/03-cabal-members.png`.

The format of this doc is in [App journeys](../README.md).

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Actors A and B have signed in once (`auth/sign-in`), and their `privy_user_id` is in `apps/mobile/qa/journeys/accounts.tsv`. Only A drives the app |
| P2 | The dev database is migrated (`just migrate db`). `scripts/qa/journey.py` starts the backend with `just run backend` |
| P3 | `apps/mobile/qa/journeys/cabals/info-and-members.setup.sh` ran right before S1. It marks A and B as done with onboarding and sets their display names. A creates the cabal `QA info {QA.run}` with "People I pick" for who votes, and B joins it through the API, so A votes and B does not. The setup hands the cabal id, A's and B's user ids and B's display name to the test |

## Scenarios

### S1 The members on About

Starts signed in (auth/sign-in).

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S1.1 | A | `openCabal(named:tab:)` | the Cabals tab, the tile for the cabal, then `cabal-tab-about` | `QA info {QA.run}`, tab `about` | `cabal-header-name` reads `QA info {QA.run}` within 15 s |
| S1.2 | A | read | `cabal-members` | | Within 10 s `cabal-member-<A id>` reads "You" and "Creator", and `cabal-member-<B id>` names B |
| S1.3 | A | tap | `cabal-members-see-all` | | The link reads "View all 2", and the screen titled "Members" shows `members-list` within 15 s |

### S2 Make B a voter by proposal

Starts where S1 left off: on the Members screen.

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S2.1 | A | long press | `cabal-member-<B id>` | | The menu offers `cabal-voters-propose-voter` "Propose making a voter" within 5 s |
| S2.2 | A | tap | `cabal-voters-propose-voter` | | The sheet "Propose a rule change" opens and `cabal-rule-proposal-words` reads "Make", B's name and "a voter" within 10 s |
| S2.3 | A | tap | `cabal-rule-proposal-propose` | | The toast "Proposed. Your cabal votes on it." shows within 10 s |
| S2.4 | A | back, tap, tap, then pick and hold | `cabal-tab-portfolio`, `cabal-open-proposal-open-<id>`, then `proposal-vote-yes` | | The toast "Voted Yes." shows within 10 s. A is the only voter, so the proposal passes |
| S2.5 | A | back, tap, tap, then long press | `cabal-tab-about`, `cabal-members-see-all`, then `cabal-member-<B id>` | | The menu offers "Propose removing as voter" within 20 s: B votes now |

## Ground truth

`apps/mobile/qa/journeys/cabals/info-and-members.truth.sh` reads `cabal_members`. `QA info {QA.run}` has two members and both can vote, so the proposal passed and reading the screens wrote nothing.

## Known failures on staging

None known.

## Not covered

- The Requests tab and approving a request. [cabals/approve-request](approve-request.md) and [cabals/join](join.md) cover them.
- Invite to this cabal and Leave cabal. [cabals/invite](invite.md) and [cabals/leave](leave.md) cover them.
- Making B an admin, which shares the sheet and `cabal-voters-propose-admin`.
