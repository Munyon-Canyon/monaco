# Governance

**Governance owns proposals and votes: `proposals` and `ballots`.** A voter proposes a buy or sell of one xStock, the voters vote until close, and a passed proposal hands off to trading through one event. Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## Tables

- **`proposals`.** Cabal, proposer, `side` (buy or sell, GOV3), asset, amount (USDC micros for a buy, asset base units for a sell), the quote seen at proposal time, and a snapshot of the rules it started with: `threshold_votes`, `voter_count`, `expires_at`, `slippage_bps`, `max_trade_bps`. `status` is open, passed, failed, expired, withdrawn, voided, executed or execution_blocked.
- **`ballots`.** One row per eligible voter, written when the proposal is created. `choice` yes or no, NULL until cast; `cast_at`. A vote is an `UPDATE` of an existing row, so a person outside the voter set has no row to vote with.

## Flows

### 09 Propose trade

- **Command.** `POST /v1/cabals/{id}/proposals` runs `ProposeTrade`.
- **Checks, in order.** Signed in and not banned (`Unauthorized`, `identity/contract.Users.Standing`). A member of the cabal (`NotCabalMember`). The asset exists and is tradable (`AssetNotFound`, `AssetUntradable`, `AssetPaused`, from `market/contract.Assets`). A live price exists (`PriceUnavailable`). A Jupiter quote exists (`NoRoute`, `JupiterUnavailable`, from `trading/contract.Quotes.Quote`). A buy fits the pot's cash (`PotExceeded`) and a sell fits the pot's units of that asset (`CabalSharesShort`), both from `treasury/contract.Pots.Snapshot`. The amount is at most `max_trade_bps` of pot value (`OverTradeCap`, GOV5). Bad amounts or sides are `InvalidInput`.
- **Transaction.** Insert the proposal with the rules snapshot. Insert one ballot per person in `cabal/contract.Members.VoterSet`, with the proposer's ballot cast yes. Write the event.
- **Emits.** `proposal.created`. Consumed by `social.feed.proposal_created` (the proposal feed item, whose thread holds the comments), `notify` (the "proposal opened" push to the other voters), ops `analytics`.
- **Writes.** `proposals`, `ballots`, `events`.
- **Money.** None moves. The pot checks here are advisory. Trading re-checks cash, units, caps and price under `LockCabal` at execution (TRA2), because the pot can change during the vote.

### 10 Vote and close

- **Commands.** `POST /v1/proposals/{id}/votes` runs `CastVote`. `GET /v1/proposals/{id}/votes` runs `ListVotes`. `poller:governance.proposal_expiry` runs `ExpireProposals`.
- **Cast.** Lock the proposal row. Refuse a banned person (`Unauthorized`, `identity/contract.Users.Standing`). Refuse if closed (`ProposalClosed`), missing (`ProposalNotFound`), the person is not a member (`NotCabalMember`) or has no ballot (`NotAVoter`). Update the ballot where `choice IS NULL`. A repeat vote returns the existing ballot unchanged; there is no undo and no side change (GOV1). Then count: yes at or above `threshold_votes` passes; no votes that make the threshold unreachable fail it.
- **Expire.** Every 15 s, open proposals past `expires_at` become `expired`, one guarded update per proposal.
- **What people see (GOV4).** While open, a member who has cast a ballot sees the yes and no totals. A member who has not cast one, including a member outside the voter set, sees only how many have voted. After close, everyone sees each voter's name and side. There is no per-cabal setting. `ListVotes` applies the rule on the server, and the feed card uses the same function. Totals never reach a client that may not see them.
- **Emits.** `vote.cast`, and on close exactly one of `proposal.passed`, `proposal.failed`, `proposal.expired`. Consumed by `trading.engine` (on `proposal.passed`), `social.feed.vote_cast`, `social.feed.proposal_passed`, `social.feed.proposal_failed`, `social.feed.proposal_expired`, `social.thread.proposal_failed`, `social.thread.proposal_expired` (system replies, SOC2), ops `analytics`.
- **Writes.** `ballots`, `proposals`, `events`.
- **Money.** None moves here. The close and its `proposal.passed` event commit together, so a passed proposal always reaches trading, and a retry cannot pass it twice.

### 13 Withdraw proposal

- **Command.** `DELETE /v1/proposals/{id}` runs `WithdrawProposal`.
- **Rules.** Proposer only (`NotProposer`). Open only (`ProposalClosed`). Refused once any ballot other than the proposer's is cast (`WithdrawNotAllowed`).
- **Emits.** `proposal.withdrawn`. Consumed by `social.feed.proposal_withdrawn`.
- **Writes.** `proposals`, `events`.
- **Money.** None.

### 13a Void proposal

- **Command.** `POST /v1/admin/proposals/{id}/void` runs `VoidProposal`. Admin only, reason required.
- **Rules.** The proposal is open or passed (`ProposalClosed` otherwise). Takes `treasury/contract.Pots.LockCabal`, the lock trading holds while it inserts a swap. Under it, refused while trading has a live swap for it (`LiveSwapExists`, from `trading/contract.Swaps.HasLiveSwap`). Trading re-reads the proposal's status under the same lock before it inserts a swap, and drops a voided proposal.
- **Emits.** `proposal.voided`, `admin.action`. Consumed by `social.feed.proposal_voided`, ops `admin.audit`.
- **Writes.** `proposals`, `events`.
- **Money.** A void never cancels a swap in flight. An operator settles a stuck swap with flow 48 first.

## Trade hand-off

- **Out.** `governance/contract.ProposalPassed` carries the proposal id, cabal, side, asset, amount, the quote at proposal time and the `slippage_bps` and `max_trade_bps` snapshot. Trading's `trading.engine` consumer runs `ExecuteTrade` (flow 11).
- **In.** The `governance.trade_outcome` consumer reads trading's events and moves the proposal's status: `trade.confirmed` to `executed`, `trade.blocked` and `trade.failed` to `execution_blocked`, `trade.retry_requested` back to `passed` (flows 11, 12, 48). Each move is a guarded update from the expected status, so a replayed event changes nothing. `proposal.executed` and `proposal.execution_blocked` are trading's events (flow 11), not governance's.

## Consumers

- **`governance.ban_voids`.** On a ban in `user.account_status_changed`, voids the banned person's open proposals that have no live swap. Their uncast ballots stay, and `CastVote` refuses them while banned (flow 10), so open proposals keep the threshold they started with.
- **`governance.trade_outcome`.** See the trade hand-off.

## Contract

- **Events.** `proposal.created`, `vote.cast`, `proposal.passed`, `proposal.failed`, `proposal.expired`, `proposal.withdrawn`, `proposal.voided`.
- **`Proposals`.** `Proposal(id)`, `ForExecution(tx, id)` (trading re-reads status, side, asset and amount under `LockCabal` and drops a voided proposal), `Card(id, viewer)` (status plus the GOV4-filtered tally, for the feed), `OpenFor(cabal)`, `UncastVoters(id)` (for notify's reminders).
- **Imports.** Platform, `identity/contract`, `cabal/contract`, `market/contract`, `treasury/contract`, `trading/contract`. `admin.action` uses `platform/events.AdminAction`.
