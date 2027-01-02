# All proposals (`PendingVotesRoute`)

Opened from Home's "See all". The title is "All proposals" over an "Open" / "Closed" control (`proposals-segment-open`, `proposals-segment-closed`).

| Segment | Shows |
| --- | --- |
| Open | A [proposal card](proposal-card.md) for each proposal that needs or has your vote, then a row for each passed proposal whose trade has not finished: the stock and amount, the status line and a badge ("Pending"), with a chevron. Empty: "No open proposals" / "New ideas will appear here. Closed decisions remain in the cabal history." with "Choose a proposal", which opens the Cabals tab (`pending-votes-empty`) |
| Closed | `GET /v1/me/proposals` (default filter `closed`), read when the segment first opens and paged as the last row appears. Each row carries "Pending", "Expired", "Blocked", "Not approved", "Withdrawn" or "Voided". Loading: four row skeletons (`Loading closed proposals`). Failed: "Couldn't load this view" with "Try again" (`closed-proposals-error`). Empty: "No closed proposals yet." (`closed-proposals-empty`) |

Loading is skeletons ("Loading proposals"). Error is "Couldn't load this view" with "Try again" (`pending-votes-error`). Pull to refresh.
