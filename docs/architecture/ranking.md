# Ranking

**Ranking owns no table. It values every pot once a minute and serves the leaderboard from one materialized view, `leaderboard`.** The board ranks by percent return, with the dollars made beside it (D2). Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## What it reads and writes

- **Writes.** Cabal rows in `value_points`, through `market/contract.History.Append`. Market owns the table; ranking is the only caller that appends cabal rows.
- **Owns.** The `leaderboard` materialized view and its migration. The view is not one of the 28 tables.
- **Reads.** Prices through `market/contract.Prices`, holdings and shares through `treasury/contract.Pots` and `Balances`, net flows through `ledger/contract.Flows`. The view reads `value_points`, `ledger_entries` and `balances` in SQL. This is the only cross-module SQL read, and it is read-only. Postgres refuses a migration that drops or retypes a column the view uses, so a breaking ledger change fails loudly.

## The numbers

- **Pot value.** Cash plus each asset's units times its latest price. Rounded down to the micro-dollar, the same direction as share rounding, so the pot never shows more than it holds.
- **Member value.** Pot value times the member's shares over the pot's total shares, rounded down. The sum of member values may fall short of pot value by at most one micro-dollar per member. It is never above it.
- **Range return.** `gain = end value - start value - net flows in range`. `base = start value + money put in during the range`. Percent return is `gain / base`. This is the simple Dietz return, so money put in is not counted as profit.
- **Range start.** The latest `value_points` row at or before the start of the range. ALL starts at the subject's first row. A subject with no row before the range start uses its first row in the range.
- **Who is ranked.** A subject whose base is under one cent gets dollars but no percent and sorts last.
- **Prices are marks.** See [market.md](market.md#prices-are-marks).

## Flows

### 19 Value pots and rank

- **Command.** `poller:ranking.valuation` runs `RunValuation`, every minute.
- **Steps.**
  1. Read the latest asset prices from `market/contract.Prices`. If any price a pot holds is older than five minutes, stop with `PricesStale` and write nothing, so the board keeps the last good values instead of a stale drop.
  2. For each active cabal, read holdings and member shares from `treasury/contract`. Check that member shares sum to the pot's total shares. If not, skip that cabal, log `ConservationBroken` with the cabal id and both sums as fields, and alert. The other cabals still write.
  3. In one transaction, append one cabal row per pot to `value_points` with `subject_kind = cabal`, the minute `ts`, `value` and `total_shares`, with `ON CONFLICT (subject_kind, subject_id, ts) DO NOTHING`. Write the `ranking.snapshot_written` outbox event in the same transaction.
  4. After commit, `REFRESH MATERIALIZED VIEW CONCURRENTLY leaderboard`. The view has a unique index on `(subject_kind, subject_id, cabal_id, range)`, which `CONCURRENTLY` needs, so reads never block on a refresh.
- **Crash point.** Before commit nothing is written. After commit the view stays one minute old until the next run. A replayed minute hits the unique key.
- **Emits.** `ranking.snapshot_written` (the minute and the list of cabal ids). Consumed by `ranking.hints`.
- **Writes.** `value_points` (cabal rows, through market), `events`.
- **Money.** None moves. Rounding goes toward the pot, as above.

### 43 Leaderboard

- **Queries.** `GET /v1/leaderboards/cabals` runs `ReadCabalBoard`. `GET /v1/leaderboards/people` runs `ReadPeopleBoard`. `GET /v1/cabals/{id}/leaderboard` runs `ReadMembersBoard`.
- **Parameters.** `range` is one of `1H`, `1D`, `1W`, `1M`, `ALL` (`InvalidInput` otherwise). People takes `filter=friends`. All three take a cursor and a page size.
- **Rows.** Each row has rank, subject, percent return, dollars made, and value now. Rank orders by percent return, then dollars, then subject id, so ties are stable across pages.
- **Cabal board.** `subject_kind = cabal`. Banned cabals are left out.
- **People board.** `subject_kind = person`: a person's value is the sum of their member values across cabals, and their flows are the money they moved into pots (flow 07) and the cash-out proceeds they took out (flow 14). Deposits to personal cash are not flows, since personal cash is not part of member value. Banned and deleted people are left out. With `filter=friends`, the query adds `subject_id = ANY($following)`, with the list from `social/contract.Follows.Following(viewer)` plus the viewer. It is a filter on the same view, not a SQL join on `follows` (SCOPE1).
- **Members board.** `subject_kind = member`, one row per active member of the cabal. Only a member of the cabal can read it (`CabalNotFound` for a cabal that does not exist or that the viewer cannot see, so the route does not reveal private cabals).
- **Blocks.** People the viewer blocked, or who blocked the viewer, are left out of the People and Members boards, from `identity/contract.Blocks`.
- **Emits.** None.
- **Writes.** None.
- **Money.** None.

## Consumers

- **`ranking.hints`.** On `ranking.snapshot_written`, publishes one "refresh the board" message to the leaderboard Ably channel and one per cabal channel, through `platform/realtime`. It carries ids and the minute, never values. The app refetches the board.

## Contract

- **Events.** `ranking.snapshot_written`.
- **`Values`.** `CabalValue(cabal, at)` and `PersonValue(user, at)`, for the profile and cabal headers, read from the view.
- **Imports.** Platform, `identity/contract`, `cabal/contract`, `market/contract`, `treasury/contract`, `ledger/contract`, `social/contract`.
