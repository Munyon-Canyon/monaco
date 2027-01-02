# Leaderboard (`LeaderboardRoute`)

Drawing: `leaders` in [layouts.html](../design/layouts/layouts.html). It ranks dollars and percent, never right calls.

`LeaderboardRoute(board:range:)` opens on People and Month by default; a period the menu does not offer opens All time. The model is `LeaderboardPageModel` over `GET /v1/leaderboards/people` and `/cabals` with `sort=pnl`.

- The title "Leaderboard" (`leaderboard-large-title`) folds into the bar on scroll. Under it are the chips People, Cabals and Friends and the period menu (`leaderboard-period`: Day, Week, Month, All time).
- Each row (`leaderboard-row-<id>`, `RankedRow`) has the rank, the picture, the name, the dollars and the percent. A cabal also draws its profit line for the period as a small ribbon, from `GET /v1/cabals/{id}/value-history`. People have no line, because the API gives no history for other people. A person opens `UserProfileRoute`, a cabal `CabalRoute`.
- Your row reads "You" on a raised band. When you are below the loaded rows it is docked above the tab bar (`leaderboard-docked`).
- Friends is the people board with `filter=friends`.
- The last row loads the next page.

States: seven row skeletons (`leaderboard-loading`), empty (`leaderboard-empty`), failed with "Try again" (`leaderboard-error`). A failed refresh keeps the rows and shows a toast. Analytics: screen `leaderboard`, steps `leaderboard_tab_selected` and `leaderboard_period_selected`. Harness: `-MonacoLeaderboardSample <people|peopleDocked|cabals|friends|friendsEmpty|empty|loading|error>`.
