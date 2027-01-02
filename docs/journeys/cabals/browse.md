---
id: cabals/browse
title: Browse and search cabals
version: 12
milestone: M10
requires: [auth/sign-in]
actors: [A]
flows: [03]
xcuitest: [apps/mobile/MonacoUITests/Journeys/CabalsBrowseJourney.swift, apps/mobile/MonacoUITests/Journeys/CabalsBrowseJourneyUITests.swift]
---

# Browse and search cabals

A member opens the Cabals tab, sees their cabals as picture cards, opens one, then searches public cabals and asks to join one from the search rows. A second scenario presses and holds a card and reads the actions menu. The rules are [Cabals](../../architecture/cabals.md#join-and-access-requests). The drawing is `cabalscov` in `docs/design/layouts/layouts.html`.

A step that says "Find a cabal" taps `cabals-search-button` on the Cabals tab, then types into the search field. The "+" round (`cabals-new-button`) opens a sheet with "Start a cabal" and "Join a cabal".

The format of this doc is in [App journeys](../README.md).

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Actor A has signed in once (`auth/sign-in`), and its `privy_user_id` is in `apps/mobile/qa/journeys/accounts.tsv` |
| P2 | The dev database is migrated (`just migrate db`). `scripts/qa/journey.py run` starts the backend with `just run backend` |
| P3 | `apps/mobile/qa/journeys/cabals/browse.setup.sh` ran right before the scenario. It marks A as done with onboarding. A creates `QA mine {QA.run}` and `QA spare {QA.run}`, so A holds two cabals. A new dev user "QA host" creates the cabal `QA ask {QA.run}` |

## Scenarios

### S1 Tiles, search and request

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S1.1 | A | tap | the Cabals tab | | `cabals-grid` has the "My cabals" header and a card `cabals-tile-<id>` naming `QA mine {QA.run}` within 15 s, and `cabals-search-button` shows above it |
| S1.2 | A | tap, tap, then go back | `cabals-new-button`, `cabals-menu-join`, `BackButton` | | The sheet "Add a cabal" shows `cabals-menu-start` and `cabals-menu-join` within 10 s, and Join a cabal opens `join-link-field` within 10 s |
| S1.3 | A | tap | the `cabals-tile-<id>` for `QA mine {QA.run}` | | The cabal title (`cabal-inline-title` on Chat, or `cabal-header-name`) reads `QA mine {QA.run}` within 15 s |
| S1.4 | A | wait for the toast to close, go back, open Find a cabal, then type | the search field | `QA ask {QA.run}` | One `cabals-search-result-<id>` names `QA ask {QA.run}` with "1 member", and its `cabals-search-enter-<id>` reads "Request" and is labelled "Request to join QA ask {QA.run}" within 10 s |
| S1.5 | A | tap | the `cabals-search-enter-<id>` | | The toast "Request sent. You'll be in once the creator says yes." shows within 10 s, and the row shows `cabals-search-requested` "Request pending", with the notice "Your request to join QA ask {QA.run} is pending." above the list |

### S2 Long press a tile

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S2.1 | A | go back from Find a cabal, tap, then press and hold | `BackButton`, the Cabals tab, then the `cabals-tile-<id>` for `QA mine {QA.run}` | | The menu shows "Fund" (`cabals-menu-fund`), "Propose buy", "Invite" and "Share" within 10 s, and no "Vote on …" item, since the cabal has no open vote |
| S2.2 | A | tap, then tap | "Fund", then `amount-keypad-close` | | `amount-keypad-screen` shows within 10 s; after closing it the Cabals tab shows again with `cabals-grid` |

## Ground truth

`apps/mobile/qa/journeys/cabals/browse.truth.sh` reads the run's cabals. After S1, A has a pending request on `QA ask {QA.run}`.

## Known failures on staging

None known.

## Not covered

- "Top cabals": it depends on the cabals' profit, which a setup cannot seed without moving money.
- The request and unread counts on a card. The card no longer draws them and reads them out in its VoiceOver value. `cabals/approve-request` covers the requests themselves on the cabal screen, and chat waits on #623.
- The vote-needed badge and the "Vote on …" menu item, which need an open vote. `vote/*` journeys cover the vote.
- The "Invite" and "Share" menu items beyond their presence: [cabals/invite](invite.md) covers the invite sheet.
- Dragging a tile to reorder it.
- The "Invited" tile: [cabals/invite](invite.md) covers it.
- The Cabal leaderboard: covered by [ranking/leaderboards](../ranking/leaderboards.md) (#6577).
- "Start a cabal": `cabals/create-cabal` covers the "+".
