# Proposal card

Used by Home's "Needs your vote", the cabal's proposals and [All proposals](all-proposals.md) (#612). The card is drawn in the F proposal frames ([04-proposal-light](../design/f/screens/04-proposal-light.png), [04-proposal-passed](../design/f/screens/04-proposal-passed.png)); compare it with Home's Proposals section. It is a `MonacoCard`. Nothing on it casts a vote: members vote on the proposal screen. Every badge, button title, note and footer string comes from `ProposalBadge` and `ProposalCardCopy` in MonacoCore, keyed by `ProposalState`.

| Part | Shows |
| --- | --- |
| Top row | The proposer's avatar and the cabal name from `cabal_name` (the proposer's name when it is empty), and the status badge on the right (`proposal-status-chip`) |
| Instrument row | `StockMark`, "Buy NVIDIA" or "Sell NVIDIA", "$400.00 from the cabal pot" (a sell reads "0.6 shares from the cabal's holding"), and one small button that opens the proposal. At accessibility sizes the button drops below the text |
| Note | One line, "5 yes votes needed · Closes in 8h" while open (`proposal-closes-in`), a sentence about the outcome once closed. A paused cabal adds "Trading is paused. If this passes, it won't buy until trading resumes." (`proposal-paused-caption`) |
| Footer | A ruled row that opens the proposal: an icon, the tally "3 yes · 1 no · 4 not voted" while open or the outcome line, and a chevron |

| State | Badge | Button | Footer |
| --- | --- | --- | --- |
| Open, can vote, no ballot | "Needs your vote" | "Review" (primary) | Tally, muted |
| Open, voted | "You voted Yes" or "You voted No" | "Review vote" | Tally, muted |
| Open, cannot vote | "Voting open" | "Review" | Tally, muted |
| Passed | "Execution pending" (warn) | "View status" | "Approved by the cabal · Not completed", warn |
| Executed | "Executed" | "View trade" | "Trade confirmed · View the original decision", gain |
| Expired | "Expired" | "View decision" | "Voting closed · No trade placed", muted |
| Trade blocked or swap failed | "Trade not completed" (negative) | "View status" | "Decision retained · No completed trade", loss |
| Did not pass | "Not approved" | "View decision" | "Voting closed · No trade placed", muted |
| Withdrawn, voided | "Withdrawn", "Voided by Monaco" | "View decision" | "Voting closed · No trade placed", muted |

The card is one VoiceOver element, "<cabal>: <badge>. Buy NVIDIA, <amount line>. <note>", with the button and the footer as actions.
