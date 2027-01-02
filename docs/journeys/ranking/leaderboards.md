---
id: ranking/leaderboards
title: Leaderboard C
version: 10
milestone: F launch (phase 1)
requires: [auth/sign-in]
actors: [A]
flows: []
xcuitest: [apps/mobile/MonacoUITests/Journeys/RankingLeaderboardsJourney.swift, apps/mobile/MonacoUITests/Journeys/RankingLeaderboardsJourneyUITests.swift]
---

# Leaderboard C

Monaco ranks right calls, never dollars. Profile has one standing line ("5 of 7 right this month · 8th of 24") that opens the Leaderboard page: the periods Week, Month and All time, the tabs People, Cabals and Friends, the You card, "Top three", "Around you", and the members still under the five-vote floor. A member needs at least 5 resolved votes in the period to rank, else the row reads "n more to rank". The design frames are `13-leaderboard-C-people`, `-C-cabals`, `-C` (Friends), `-C-unranked` and `02-home-dark`.

The format of this doc is in [App journeys](../README.md).

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Actor A has signed in once (`auth/sign-in`), and its `privy_user_id` is in `apps/mobile/qa/journeys/accounts.tsv`. Only A drives the app |
| P2 | The dev database is migrated (`just migrate db`). `scripts/qa/journey.py run` starts the backend with `just run backend` |
| P3 | `apps/mobile/qa/journeys/ranking/leaderboards.setup.sh` ran right before S1. It marks A as done with onboarding, then runs `qa_flow_seed 19a ok` (`F19aResolveCallsOK`, which seeds eight voters with 5, 8, 7, 6, 5, 5, 5 and 2 resolved votes this month under fresh users). The seed does not use A, so the setup moves the votes of the third voter (7 resolved, 4 right, 57%, below the top three) to A. S2 and S3 run with no setup of their own. The S1 setup also ends every live follow by A (`DELETE /v1/users/{id}/follow`), so A follows nobody and the Friends tab holds A alone |

## Scenarios

### S1 The Cabals tab opens the Leaderboard

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S1.1 | A | tap, then tap | the Cabals tab, then `cabals-top-leaderboard` | | `leaderboard-page` shows within 15 s with the "Cabals" chip selected and `leaderboard-period` reading "Month" |
| S1.2 | A | read | each `leaderboard-row-<id>` | | Every row reads dollars and "percent", and no row reads right calls. A board with no ranked cabal shows `leaderboard-empty` |
| S1.3 | A | tap, then tap | `leaderboard-period`, then "Week" | | `leaderboard-period` reads "Week" within 10 s and the rows read as in S1.2 |

### S2 People

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S2.1 | A | tap, tap, then tap | the Cabals tab, `cabals-top-leaderboard`, then the "People" chip | | The chip is selected and the rows read as in S1.2 within 15 s |

### S3 Friends with no follows

| Step | Actor | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- | --- |
| S3.1 | A | tap, tap, then tap | the Cabals tab, `cabals-top-leaderboard`, then the "Friends" chip | | `leaderboard-empty` shows within 15 s, because A follows nobody |

## Ground truth

`apps/mobile/qa/journeys/ranking/leaderboards.truth.sh` reads `call_voters`. After the run, A still has seven vote rows and the unranked voter two, so reading the boards wrote and lost nothing.

## Known failures on staging

None known.

## Not covered

- The Friends tab with follows. That needs a seeded follow and belongs to `social/follow-and-boards`.
- The order of the rows and the exact figures. They need portfolio history, which the setup does not seed.
- Your own row and the docked row. `RankedRowTests` and the sample screens cover them.
