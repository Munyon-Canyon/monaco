# Step 8: Markets and a stock

- **Screens:** `mk3` `results` `nomatch` `stock4` `stockabout`
- **State:** Done.
- **Looked at:** every Markets, search and stock page state, with Large Text and Reduce Motion.

## Parts to reuse

`docs/screens/markets.md` and `docs/screens/stock.md` describe every state. Later steps can reuse these parts:

- `MarketsTileRail` is a titled rail of stock tiles. `MarketsWatchRow` is the 68 pt stock row, and `MarketsRowFrame` is its frame for people and cabals.
- `MonacoSparkline` now draws a small ribbon everywhere it is used.
- `MonacoSearchField` is 50 tall with a round clear button, as in the system page.
- `AssetDiscussionModel` reads the posts about one stock and the trades that put faces on its chart.

## Not in the API

- A company description, usual-day volume, revenue, profit, price to earnings, dividend, next earnings, analysts and company facts. About leaves them out.
- Moves over a week. Markets says "Big movers today".
- How often a person posted about a stock. Search shows the handle.
