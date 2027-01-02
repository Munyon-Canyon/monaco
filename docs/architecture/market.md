# Market

**Market owns the stock catalog and price history: `assets` and `value_points`.** It syncs the list of tradable xStocks (MAR2), samples their prices every minute, loads old chart prices from CoinGecko once (MAR1), and turns a big daily move into a feed post. Quotes for trades are trading's job, not market's (MAR3). Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## Tables

- **`assets`.** One row per xStocks token on Solana: `symbol`, `mint` (unique), `decimals`, `display_name`, `logo_url`, the UI multiplier columns, `issuer_tradable`, `tradable_override`, `popular_rank`, `verified_at`, `enabled`, and the 24-hour volume (db-collapse section 8). Tradable means `enabled` and `issuer_tradable`, unless `tradable_override` says otherwise. An operator pause is `tradable_override = false` on an issuer-tradable asset, reported as `AssetPaused`.
- **`value_points`.** `(subject_kind, subject_id, ts, value)`, primary key on the first three. `subject_kind` is `asset` or `cabal`. Cabal rows also carry `total_shares`, and ranking appends them through `contract.History.Append`. Asset rows come from flows 18 and 50. The day range for a chart is a query on this table, not a table.

## Prices are marks

**A price here is never what anyone is paid.** Market prices value pots for display and ranking, gate proposals on "a live price exists", and draw charts. A trade executes at the Jupiter quote trading gets at execution time, and a cash-out pays what its sale raised (TRE1).

## Flows

### 18 Prices

- **Command.** `poller:market.prices` runs `SamplePrices`, every minute.
- **Steps.**
  1. Read prices for every enabled asset from the Jupiter price API through `platform/jupiter`, in one batched call. `JupiterUnavailable` or `UpstreamTimeout` write nothing; the next minute runs again.
  2. In one transaction, insert one `value_points` row per asset for the minute with `ON CONFLICT DO NOTHING`, and write the `price.tick` outbox event.
  3. In the same transaction, for each asset whose price has moved 5% or more since the start of its trading day, write `asset.price_moved` with the asset, direction and percent. The event id is derived from asset, day and direction, so each asset sends at most one up and one down move per day however often the poller runs.
- **Crash point.** Before commit: nothing written, next minute retries. Replay: the unique key and the derived event id make it a no-op.
- **Emits.** `price.tick` (the minute; lets readers drop cached prices). `asset.price_moved`, consumed by `social.feed.price_moved`, which writes the `price_move` feed item.
- **Writes.** `value_points` (asset rows), `events`.
- **Money.** None.

### 49 Sync the stock catalog

- **Command.** `poller:market.catalog` runs `SyncCatalog`, hourly.
- **Steps.** Read the token list from the xStocks API. Upsert `assets` on `mint`: insert new tokens with `enabled = false` until an operator verifies them, and update `issuer_tradable`, names, logos and volume on existing ones. A token missing from the list is marked `issuer_tradable = false`, never deleted, because proposals, ledger rows and history point at it.
- **Errors.** `UpstreamUnavailable` changes nothing.
- **Crash point.** The upsert runs in one transaction, so a crash leaves the old catalog.
- **Emits.** None.
- **Writes.** `assets`.
- **Money.** None. An asset that stops being tradable makes new proposals fail with `AssetUntradable`; it never sells anything on its own.

### 50 Backfill price history

- **Command.** `monacoctl market backfill-prices [--asset <symbol>]` runs `BackfillPrices` (the `ops:BackfillPrices` trigger), once at launch and for an asset added later.
- **Steps.** For each asset, read daily prices from CoinGecko, oldest first, and insert `value_points` rows with `ON CONFLICT (subject_kind, subject_id, ts) DO NOTHING`, in batches of one transaction each. Live samples from flow 18 extend the history.
- **Errors.** An unknown symbol is `AssetNotFound`. CoinGecko's limit is `RateLimited`, after which the command waits and resumes; `UpstreamUnavailable` stops it.
- **Crash point.** Each batch commits alone; a rerun fills the rest.
- **Emits.** None.
- **Writes.** `value_points` (asset rows).
- **Money.** None.

## Consumers

None. Market reads no other module's events.

## Contract

- **Events.** `price.tick`, `asset.price_moved`.
- **`Assets`.** `Asset(id)`, `BySymbol(symbol)`, `Tradable(id)` returning tradable, untradable or paused (for governance's checks).
- **`Prices`.** `Latest(assets)` with each price's time, so callers can refuse stale prices (`PriceUnavailable`).
- **`History`.** `Series(subject, range)` for charts, and `Append(cabal rows)` for ranking.
- **Imports.** Platform (including `platform/jupiter` and `platform/coingecko`). No other module.
