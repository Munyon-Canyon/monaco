# Info sheet (`MonacoInfoSheet`)


F frames: [12-info-sheet](../design/f/screens/12-info-sheet.png).

A half sheet with a title, a close button, one explanatory line, a ruled card of facts and a full-width "OK". It fits 426 pt and gains the large detent at accessibility text sizes. Two contents:

- **Market stats** (`market-stats-sheet`). Opens from the i beside Price on the proposal screen and from the Market stats i on the stock screen. Rows: Source (Jupiter, CoinGecko or "—"), Updated (the time today, else "Oct 20", or "Not priced yet") and Checked (the polling cadence: "Every 2 min", "Every 30 s", "Every min").
- **Secondary estimate** (`estimate-info-sheet`). Opens from the i beside Estimate on a pre-IPO proposal. Rows are the Last round and Secondary estimate ledger lines.
