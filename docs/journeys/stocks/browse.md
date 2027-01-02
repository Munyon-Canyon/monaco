---
id: stocks/browse
title: Browse stocks
version: 9
milestone: M11
requires: [auth/sign-in]
actors: [A]
flows: []
xcuitest: [apps/mobile/MonacoUITests/Journeys/StocksBrowseJourney.swift, apps/mobile/MonacoUITests/Journeys/StocksBrowseJourneyUITests.swift]
---

# Browse stocks

A signed-in member opens the Markets tab, reads the search "Search stocks" and the filter menu with All, Watchlist, Pre-IPO and Held, searches by name, chooses Pre-IPO and Held, finds nothing for a nonsense query, and pulls to refresh. The spec is [Markets tab](../../screens.md#markets-tab) and the drawings `mk3`, `results` and `nomatch` in `docs/design/layouts/layouts.html`.

The format of this doc is in [App journeys](../README.md).

## Preconditions

| Id | What must be true |
| --- | --- |
| P1 | Everything [auth/sign-in](../auth/sign-in.md) needs |
| P2 | Before each scenario, `scripts/qa/journey.py` runs `apps/mobile/qa/journeys/stocks/browse.setup.sh` with the scenario id. It runs `apps/mobile/qa/journeys/stocks/browse.catalogue.sql`, which upserts four catalogue rows into `assets`, marked chain-checked and tradable by override, and two `price_points` samples for each, stamped six days ago and now. No step taps to create them |
| P3 | `JRNYAx` is an `equity` named "Journey Alpha" with `popular_rank` 1, priced $123.45. `JRNYPx` is a `pre_ipo` named "Journey Private", priced $50.00. `JRNYZx` is an `equity` named "Journey Zulu" with no `popular_rank`, priced $10.00. The fourth row, `JRNYQx`, is a second listing of "Journey Private" that [stocks/asset-detail](asset-detail.md) reads |
| P4 | The market data is the seeded rows. The run never calls the live Jupiter API: `journey.py` starts the local backend, and the steps read only what `GET /v1/assets` serves from the database |
| P5 | Before S1 the setup takes A out of every cabal that holds a stock (journeys like governance/propose-sell seed one through `qa_seed_scenario cabal-with-confirmed-trade A`), so S1.5's Held empty state does not depend on journey order. A later journey that seeds holdings for A must not rely on browse |

## Scenarios

### S1 Browse with the filter menu

Starts signed in (auth/sign-in).

| Step | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- |
| S1.1 | tap | the Markets tab, `tab-assets` | | Within 15 s, `assets-root` shows under the large title "Markets", with `monaco-search-field` holding the placeholder "Search stocks" and the menu `markets-menu` with the value "All". The menu lists All, Watchlist, Pre-IPO and Held |
| S1.2 | type | `monaco-search-field` | `Journey` | Within 15 s, `assets-row-JRNYAx` shows reading "JRNYA", "Journey Alpha" and "$123.45", and there is no `stocks-sort` and no `stocks-filter` |
| S1.3 | clear the search, then choose | "Clear search", then Pre-IPO in `markets-menu` | | Within 10 s, `markets-menu` has the value "Pre-IPO" and `markets-preipo-row-JRNYPx` reads "Journey Private", "Can buy" (the seeded rows are tradable by override) and "Valued at $350B in " followed by a month, and `markets-preipo-row-JRNYAx` does not show. `markets-preipo-footer` reads "Prices are secondary-market estimates from " (the dates come from every Pre-IPO row the dev catalogue lists, so the step reads the prefix). No row on the tab keeps the old eligibility words |
| S1.4 | tap, type, then scroll to | All in `markets-menu`, `monaco-search-field`, then `assets-row-JRNYZx` | `Journey` | Within 30 s, `assets-row-JRNYZx` reading "Journey Zulu" shows. All stocks lists the whole catalogue a page at a time, so the step reaches a late name through search |
| S1.5 | clear the search, then choose | "Clear search", then Held in `markets-menu` | | Within 10 s, `markets-held-empty` shows "Your cabals don't hold any stocks yet." for a member whose cabals hold nothing |

### S2 Search

Starts signed in (auth/sign-in).

| Step | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- |
| S2.1 | tap, choose, then type | the Markets tab, All in `markets-menu` (S1 left Held chosen, and clearing the search keeps it), then `monaco-search-field` | `Journey Alpha` | Within 10 s, `assets-row-JRNYAx` shows and `assets-row-JRNYZx` does not |
| S2.2 | clear, then type | `monaco-search-field` | `zzqj{QA.run}` | Within 10 s, `assets-empty` reads "No “<query>”" and "Only stocks on Solana show here." |
| S2.3 | tap | "Clear search" | | Within 10 s, `assets-empty` is gone and `markets-menu` is back with the value "All" |

### S3 Pull to refresh

Starts signed in (auth/sign-in).

| Step | Action | Target | Input | Expect |
| --- | --- | --- | --- | --- |
| S3.1 | tap, then choose | the Markets tab, then Pre-IPO in `markets-menu` | | Within 15 s, `markets-preipo-row-JRNYPx` shows |
| S3.2 | pull down | `assets-root` | | Within 15 s, `markets-preipo-row-JRNYPx` still shows reading "Journey Private", "Can buy" and "Valued at $350B in ", and neither `assets-failed` ("Couldn't load this view") nor a toast shows |

## Ground truth

Browsing writes nothing. After a run, `apps/mobile/qa/journeys/stocks/browse.truth.sh` checks that the three seeded rows still hold the values P3 gives, so a run that read anything else read another catalogue, and that no proposal names a seeded asset. It then deletes the seeded rows and their samples, so the dev Markets tab shows only the real catalogue between runs.

## Known failures on staging

None known.

## Not covered

- The moon glyph labelled "Market closed" on a row. It shows only while the home market is closed, so a step for it passes or fails by wall-clock time. `MarketSessionCopyTests` in `packages/mobile-core` covers the session copy.
- The day change chip's value. The seeded samples sit one day apart, and the change window moves with the clock. The step reads the price, which the seed fixes.
- Popular and Big movers today. The seeded rows carry no day change a mover ranking could read, so `StocksTabSampleUITests` covers them against the sample harness (`-MonacoStocksTabSample ready`). [stocks/watchlist](watchlist.md) covers the Watchlist section, Manage and the stars.
- The People and Cabals tabs of search and the posts under Top. The seeded catalogue names no people or cabals. `StocksTabSampleUITests` covers them (`results`).
- The full-screen "Couldn't load this view" with "Try again". It needs the backend to fail mid-run, which belongs to the flow layer. `StocksTabSampleUITests` covers it (`failed`).
- The Pre-IPO row without a valuation, which falls back to its estimate line. The seeded row carries a valuation, so `StocksTabMarketsTests` covers the fallback.
- The Pre-IPO wordmark. It is decorative and hidden from VoiceOver, so `MarketsLayoutTests` covers it.
