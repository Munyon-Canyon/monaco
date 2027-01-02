# Step 5: The proposal

- **Screens:** `prop3` `voteword` `passed2` `notpassed`
- **State:** Done.
- **Looked at:** every proposal state, with Large Text and Reduce Motion, and Home, Cabal, Leaderboard, Profile and Pending votes in Inter.

## Parts to reuse

`docs/screens/proposal.md` describes every state. Later steps can reuse these parts:

- `ProposalSummary.shownTally` is nil until the viewer has voted or the vote has closed. `VoteTallyBar`, `VoteTallyEnds`, `VoteHoldButton` and `VoteCard` take optional counts, so pass it straight through. Never pass `tally.yes` to a shared part for an open vote.
- `ProposalVoteCopy.turnoutLine` gives "5 of 8 voted · 4h left".
- `VotedSheet` is the sheet after a vote. It needs a `CastVote` (the side, and what to announce once the sheet closes) and a `CommentsModel`.
- `CommentRow` and `CommentThreadView` draw every reply list. `showsHeader: false` drops the title.
- `MonacoFaceStack` takes a `size` and `maxFaces`. `MonacoMomentBackdrop` is the glow behind a full-screen moment.
