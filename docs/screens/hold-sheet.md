# Hold sheet

A half sheet that opens over any screen from a proposal id alone, for a vote push's Yes / No or a vote link. Entry point: `AppNavigator.presentVoteHold(proposalID:pick:)`, shown by `MainTabView` (`VoteHoldSheet`, model `VoteHoldModel`). One `GET /v1/proposals/{id}` loads it; the cabal comes from that response.

| State | Shows |
| --- | --- |
| Loading | Spinner (`vote-hold-loading`) |
| Ready | The proposal row, the tally and `VotePair` with the pushed side picked (`proposal-vote-yes`, `proposal-vote-no`), the status and hint lines, "Read the thesis" (`vote-hold-thesis`) |
| Already voted | "You voted Yes" with Change (`proposal-change-vote`); the pick is dropped |
| Closed | "This vote has closed." and "See the result" (`vote-hold-closed`, `vote-hold-result`) |
| View only | The read-only label (`vote-hold-view-only`) |
| Failed | The error and "Try again" (`vote-hold-failed`) |

Other identifiers: `vote-hold-sheet`, `vote-hold-close`, `vote-hold-row`. An ordinary vote turns the sheet into `VotedSheet`; closing it toasts with Undo. A vote that settles the proposal shows the settled line for 1 s, dismisses, and toasts without Undo. A refused vote toasts and keeps the sheet open on the picked side. Sample scenarios: `-MonacoProposalSample holdYes|holdVoted|holdClosed|holdViewOnly|holdCold`.
