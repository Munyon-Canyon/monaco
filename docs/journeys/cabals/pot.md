---
id: cabals/pot
title: The treasury
version: 12
milestone: M12
requires: [auth/sign-in]
actors: [A]
flows: []
xcuitest: [apps/mobile/MonacoUITests/Journeys/CabalsPotJourney.swift, apps/mobile/MonacoUITests/Journeys/CabalsPotJourneyUITests.swift]
---

# The treasury

A member opens a cabal with no money in it, reads the steps that start it, and shares it. The treasury figure and the member's share show only once the cabal holds money. The rules are [Cabals](../../architecture/cabals.md).

Old app (`c838bd24`): Cabal -> `PotSectionView.swift` and `PotMixBar.swift`: the pot value and your slice, then "Holdings" with one row per holding (`pot-row-<symbol>`) and a "Cash" row, and a row opens the asset. Spec: `CabalPotSlot`, `CabalSliceSlot` and `CabalHoldingsSlot` in [screens.md](../../screens.md#cabal-screen-cabalroute).

Frames: `docs/design/v5/screens/03-cabal-treasury.png` and `docs/design/v5/screens/11-share-A.png`.

The format of this doc is in [App journeys](../README.md).

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Actor A has signed in once (`auth/sign-in`), and their `privy_user_id` is in `apps/mobile/qa/journeys/accounts.tsv` |
| P2 | The dev database is migrated (`just migrate db`). `scripts/qa/journey.py run` starts the backend with `just run backend` |
| P3 | `apps/mobile/qa/journeys/cabals/pot.setup.sh` ran right before the scenario. It marks A as done with onboarding and sets A's display name, then A creates the cabal `QA slice {QA.run}` through the API. Nobody adds money: the pot is $0.00 and the journey moves no money |

## Scenarios

### S1 A cabal with no money shows how to start

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S1.1 | A | tap, type, then tap | the Cabals tab, then the search result for the cabal | `QA slice {QA.run}` | `cabal-header-name` reads `QA slice {QA.run}` within 15 s |
| S1.2 | A | read | `cabal-setup` | | Within 15 s the list reads "Start a cabal", "Invite friends", "Put money in" and "Propose a stock", and `cabal-empty-invite` "Invite" shows, because A is alone in the cabal |
| S1.3 | A | read | the cabal page | | `cabal-pot-value` does not exist and `cabal-share-value` does not exist: there is no money to show |

### S2 Share the cabal's gain

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S2.1 | A | back out, then call | system Back until the tab bar shows, then the cabal's search result | `QA slice {QA.run}` | `cabal-header-name` reads `QA slice {QA.run}` within 15 s |
| S2.2 | A | tap, then tap | `cabal-more-button`, then `cabal-share-button` | | F's share screen (`share-screen`, #6572) shows within 15 s |
| S2.3 | A | tap | Back | | `cabal-header-name` still reads `QA slice {QA.run}` within 5 s |
| S2.4 | A | tap, tap, then tap | `cabal-more-button`, `cabal-share-button`, then `share-copy-image` | | The dock reads "Show $", "Show trades" and "Show code", and `share-send` shows. The toast "Image copied." shows within 5 s and `share-send` still shows beside it |
| S2.5 | A | tap | Back | | `cabal-header-name` reads `QA slice {QA.run}` within 5 s |

## Ground truth

`apps/mobile/qa/journeys/cabals/pot.truth.sh` reads `cabals` and `cabal_members`. After any scenario, `QA slice {QA.run}` exists and A is its only member. The journey writes nothing else.

## Known failures on staging

None known.

## Not covered

- "Cabals like yours start with" (`cabal-starters`, #6524). The app shows it only when the cabal is funded and has no proposal yet (`CabalSetup`), and this journey moves no money.
- The treasury figure (`cabal-pot-value`), the member's share (`cabal-share-value`), the Cash row (`cabal-holdings-cash`) and a holding row (`cabal-holding-<ticker>`). Each needs a funded cabal, and this journey moves no money. `governance/propose-buy` reads them.
- The all-time chip "▲ $0.73 · all time", "38% of the pot", the allocation bar legend, and a stock row ("0.73 shares · $341.58") opening its asset. Each needs a funded pot with a buy, and this journey moves no money.
