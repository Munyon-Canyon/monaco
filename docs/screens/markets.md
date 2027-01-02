# Markets tab

Drawings: `mk3`, `results` and `nomatch` in [layouts.html](../design/layouts/layouts.html).

Large title "Markets". The tab was "Stocks", and its code and identifiers keep `StocksTab`, `tab-assets` and `assets-root`. Top to bottom:

- **Menu.** One glass round in the bar (`markets-menu`). "Show" picks All, Watchlist, Pre-IPO or Held, and the sorted lists open `MarketsListRoute`. Its value names the chosen filter.
- **Search.** "Search stocks". Typing switches the screen to search (below). "Clear search" returns to browse.
- **Popular.** A rail of up to five tiles (`markets-popular-<symbol>`) in server order: logo, name, price, signed day change.
- **Big movers today.** The same tiles (`markets-mover-<symbol>`), the biggest day move first. The API has no weekly move.
- **All stocks.** The whole catalogue, a page at a time (`markets-stocks-row-<symbol>`). A row is 68 tall: logo, name over ticker, a ribbon sparkline, price over day change.

Each other filter replaces the tiles and All stocks. Watchlist lists every star, with "Edit" (`markets-watchlist-manage`) opening `WatchlistRoute`. With no stars it shows "Add" (`markets-watchlist-add`). Pre-IPO loads when first chosen, and its rows show the valuation. Held lists what the viewer's cabals hold.

**Search.** The bar hides and the field moves to the top. The tabs are Top, Stocks, People and Cabals (`markets-search-tab-<tab>`). Top shows up to three stocks, two people with "Follow", and three posts with their reactions. It shows cabals only when no stock or person matches. A new query drops the people, cabals and posts of the last one. When every read answers with nothing, the screen is "No “<query>”" / "Only stocks on Solana show here." (`assets-empty`). A failed read never shows that line; it shows an error row with "Try again".

**States.** Loading is the skeleton shapes of the screen. A first load that fails is the full-screen "Couldn't load this view" with "Try again" (`assets-failed`). A refresh that fails keeps the rows and shows the error toast. Pull to refresh reloads everything on screen, and so does a price hint while the tab is visible.

## Where it leads

```text
Markets ┬─ row / mover tile ──▶ AssetRoute ── Buy ──▶ Pick a cabal ──▶ Amount ──▶ Review
        └─ Manage / Add ──────▶ WatchlistRoute ── row ──▶ AssetRoute
```
