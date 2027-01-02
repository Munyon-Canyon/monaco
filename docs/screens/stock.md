# Stock screen

Drawings: `stock4` and `stockabout` in [layouts.html](../design/layouts/layouts.html). A pre-IPO token has its own page, `PreIpoDetailView`.

**Stock screen** (`AssetRoute`, template `instrument`). Pushed in whichever tab opened it, with the tab bar hidden. The bar has the glass back button, the watch star (`asset-watch-star`) and Share. Once the header scrolls away, the bar reads "NVIDIA · $220.00", or the ticker when the name does not fit. Top to bottom:

- **Header.** Logo, name (`asset-detail-name`) over ticker, the price with small cents, and the day change ("+$8.82 · 4.2%"). After-hours moves, the session and notices ("This stock is unavailable for new proposals.", "Trading paused right now.") sit under it. Holding the chart replaces the price and change with the held point's.
- **Chart.** The ribbon, edge to edge, with up to three faces of people the viewer follows or shares a cabal with, where they traded. The ranges are 1D, 1W, 1M, 1Y and All. VoiceOver steps through the points. Short history reads "Price history builds up over time. The curve draws as it trades.".
- **Discussion** (`asset-tab-discussion`, the first tab). Reasons and replies about the stock, newest first: face, name, cabal and age, text and reply count (`asset-post-<id>`). A row opens the proposal or the post. Empty: "No one has posted yet".
- **About** (`asset-tab-about`). "Today" has the price range, Opened at, Last close and Traded today. "The past year" has the price range. "Size" has Market cap and Held by. A fact the API does not have is left out. "Where these numbers come from" (`asset-stats-info-button`) opens the info sheet. "In your cabals" ends the tab: one row per cabal that holds the stock (`asset-held-<cabalID>`), then one per open proposal (`asset-open-proposal-<proposalID>`).
- **Dock.** "Buy" (`asset-detail-propose-buy`) and, when a cabal of the viewer's holds the stock, "Sell" (`asset-detail-propose-sell`). Both start a proposal. "Buy" reads "Unavailable" for an untradable stock and is disabled while trading is paused.

The tabs stay pinned under the bar while the page scrolls.

**States.** Loading is the skeleton shapes. A detail that fails to load is the full-screen "Couldn't load this view" with "Try again" (`asset-detail-failed`). A chart or discussion that fails keeps the page and shows an error row. A failed refresh keeps what is on screen.

**The API does not serve** a company description, usual-day volume, revenue, profit, earnings, dividend, analyst or company facts, so About leaves them out.
