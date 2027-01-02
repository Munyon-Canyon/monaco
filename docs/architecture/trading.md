# Trading: swaps through Jupiter on Solana

**Trading executes a passed proposal as one Jupiter swap from the pot wallet, one live swap per cabal at a time, and posts to the book only what the confirmed transaction actually moved.** It also sells cash-out slices, reruns failed trades, and lets an operator settle a swap that is stuck. MAR3 and TRA1: Solana and Jupiter only; the router and `trade_routes` are gone.

- Tables owned: none of its own. It writes `money_ops` (kind `swap`), `chain_txs` (kind `swap`) and the ledger through `ledger/contract`.
- Imports: `ledger/contract`, `market/contract` (listed and paused assets, prices), `identity/contract` (pot wallet), `funding/contract` (rent), `cabal/contract` (membership, pause), `governance/contract` (the passed proposal's asset, side and amount), `treasury/contract` (queued cash-outs).

## The contract other modules use

```go
package contract

type Swaps interface {
    HasLiveSwap(ctx, tx, CabalID) (bool, error)
}

type Quotes interface {
    Quote(ctx, Asset, Side, Amount) (Quote, error)
}
```

`Quotes.Quote` is a display quote for governance (flow 09); it never fixes an execution price. The ops command of flow 48 is registered by trading in `module.go`, not called through ops.

Events (payload types in `trading/contract`): `trade.blocked`, `trade.submitted`, `trade.confirmed`, `trade.failed`, `trade.retry_requested`. Each carries the swap op id, cabal id, `proposal_id` or `parent_id`, asset, side, the amounts actually moved (on `confirmed`) or the error code (on `failed` and `blocked`). governance, social and notify read them; treasury reads those with a `parent_id`.

## Money rules for the whole module

- **One live swap per cabal (TRA2).** The checks and the swap insert run in one transaction under `LockCabal`. A swap is live from `created` until `confirmed` or `failed`. The lock plus `Swaps.HasLiveSwap` inside it refuse a second one.
- **Reserve before signing.** The swap's input moves `treasury -> venue` in the insert transaction, so no cash-out slice and no other decision can spend it. `venue` stays in pot value: a trade in flight does not move the share price.
- **Post the chain, not the quote.** On landing, the posting comes from the confirmed transaction's token balance changes for the pot wallet (`chain_txs.deltas`), never from Jupiter's quote or status. Any unused input returns to `treasury`.
- **Slippage is checked against the execution quote.** The vote-time quote is for display only. Each swap fetches a fresh Jupiter quote and sets Jupiter's slippage limit (the cabal's rule, default 1%) against it. A fill outside it fails on chain with `PriceMoved`.
- **Jupiter's status is never trusted.** Landing and failure come only from the chain, under the expiry rule in [ledger.md](ledger.md).

## Flow 11: Execute trade

**A passed proposal becomes one swap. It either fills and posts what moved, or fails and releases its reserve, and the result is posted in the proposal thread.**

| | |
| --- | --- |
| Command | `ExecuteTrade` (consumer `trading.engine` on `proposal.passed`), and the swap confirm poller `trading.swap_confirm` |
| Emits | `trade.blocked`, `trade.submitted`, `trade.confirmed`, `trade.failed`, `proposal.executed` (with `confirmed`), `proposal.execution_blocked` (with `blocked`) |
| Consumes | `proposal.passed` (governance) |
| Writes | `money_ops` kind `swap`, `chain_txs` kind `swap`, `ledger_txns`, `ledger_entries`, `balances`, `events`, `relayer_sponsor_reservations` |
| Outcomes | `ok`, `AssetUntradable`, `InsufficientFunds`, `PriceMoved`, `NoRoute`, `AssetPaused`, `CabalPaused`, `JupiterUnavailable`, `SwapFailed`, `crash:after-create`, `crash:after-sign`, `crash:after-execute`, `crash:before-commit`, `crash:after-publish` |

1. **Check and reserve.** One transaction under `LockCabal`. If a cash-out is `queued` for this cabal or another swap is live, `Open` the op in `waiting` with no reserve and ack; the `trading.swap_sweep` poller retries `waiting` ops when the pot is free, so a trade neither starves a cash-out nor dies as a dead delivery. Re-read the proposal through `governance/contract`: a voided one is dropped (flow 13a). Otherwise check the cabal is not paused (`CabalPaused`), the asset is listed and tradable (`AssetUntradable`) and not paused (`AssetPaused`), the pot holds the input (`InsufficientFunds`: USDC for a buy, the stock units for a sell), and the amount is within `max_trade_bps` of pot value now (GOV5, the proposal's snapshot; blocked with `InsufficientFunds`, a registry follow-up may add `OverTradeCap`). A failed check: `Open` the op with key `proposal:<proposal_id>` straight in `blocked` with the code, emit `trade.blocked` and `proposal.execution_blocked`. A pass: `Open` in `created`, `Post` cabal `treasury -R`, cabal `venue +R` for the input, commit. This is `crash:after-create`.
2. **Quote and sign.** Outside any transaction: lease the op, fetch a fresh Jupiter quote and swap transaction (`JupiterUnavailable` is retried, `NoRoute` fails the swap), call `funding/contract.TopUps.EnsureRent` for the output token account, Privy signs for the pot wallet, the relayer co-signs as fee payer. Before signing, trading decodes the swap and requires: input amount exactly R, output token account the pot's own, and minimum out at least R valued at the `market` price less 3% (so a bad Jupiter quote cannot set its own floor). The relayer checks no instruction moves the pot's tokens anywhere but the Jupiter program accounts of this swap.
3. **Save.** One transaction: `SaveSigned`, move to `submitted`, emit `trade.submitted`. `crash:after-sign` sits before it: the bytes were never saved or sent, the lease expires, and the confirm poller quotes and signs again on the same op.
4. **Broadcast** the saved bytes.
5. **Land** (confirm poller). When the chain reports the signature landed at finalized commitment: one transaction under `LockCabal`, `MarkChain` to `landed` with `deltas`, then `Post` from the deltas: cabal `venue -R`, cabal `treasury +(R - spent)`, cabal `external +spent` for the input; cabal `external -received`, cabal `treasury +received` for the output. Move to `confirmed`, emit `trade.confirmed` and `proposal.executed`. `crash:after-execute` sits after landing on chain and before this transaction: the poller finds the signature landed and settles it once, because `MarkChain(submitted -> landed)` is guarded.
6. **Fail.** The transaction failed on chain (`PriceMoved` for a slippage error, `SwapFailed` for any other program error), or expired under the expiry rule: `Post` cabal `venue -R`, cabal `treasury +R`, move to `failed` with the code, emit `trade.failed`.
7. **Unexpected deltas.** A landed swap whose deltas touch a mint other than its input and output, or move more input than R, is not posted by the poller. It moves to `stuck`, trading pauses the cabal through `cabal/contract` (reason `swap_stuck`), and it alerts. Flow 48 posts the observed deltas, taking any excess input from `treasury`. If `treasury` cannot cover it, the pot is short on chain: the `balances` CHECK refuses and reconcile also pauses the cabal with `reconcile_deficit`, which only a clean reconcile clears. No fund, trade or cash-out runs against the missing money; making the pot whole is an operator command outside the MVP flows (a follow-up).

**Money rules.** The amount is fixed by the proposal; the fill price is the execution price. The per-trade cap (GOV5) is checked when the proposal is made (flow 09) and again here under the lock. `crash:before-commit` in any step rolls back the status, the posting and the events together. `crash:after-publish` is absorbed by JetStream and `event_deliveries`. The registry's `treasury.trades` consumer is kept, but only to start queued cash-outs (see [treasury.md](treasury.md)); the posting happens here.

Status set for `swap`: `waiting`, `blocked`, `created`, `signing`, `submitted`, `confirmed`, `failed`, `stuck`.

## Cash-out sells (part of flow 14)

**`trading.cashout_sell` consumes `cashout.started` and sells each stock in the slice.** Same cycle as flow 11, with three differences.

- One child op per asset, key `sell:<cash_out_id>:<asset>`, `parent_id` set. The redelivered event finds the existing child and opens nothing new (`crash:after-sell-request`). The `trading.cashout_sell_sweep` poller opens any missing child for a `selling` cash-out, so a dead `cashout.started` delivery never strands a slice.
- No reserve step: the units already sit in the cabal's `cashout` account, moved there by the cash-out start. The landing posts `cashout -spent`, `cashout +usdc_received`, and the matching `external` entries. The `cashout` account is outside pot value, so a sale never moves the price for the members who stay.
- It skips the queued-cash-out, live-swap, cap and pause checks (it is part of a cash-out, not a new trade). When a check it keeps fails (`AssetPaused`, `AssetUntradable`), the child opens as `failed`, never `blocked`, so treasury returns the leg. A cash-out sell is never retryable by a member: on failure the leg returns to the pot and its shares go back ([treasury.md](treasury.md)).

## Flow 12: Retry failed trade

**Any member can rerun a failed trade once with a fresh quote. The retry is a new swap op that follows flow 11.** TRA4.

| | |
| --- | --- |
| Command | `RetryTrade` (`POST /v1/swaps/{id}/retry`); the retry itself runs in consumer `trading.engine.retry` on `trade.retry_requested` |
| Emits | `trade.retry_requested`, then `trade.blocked`, `trade.submitted`, `trade.confirmed`, `trade.failed` as in flow 11 |
| Consumes | `trade.retry_requested` |
| Writes | `money_ops` kind `swap`, `chain_txs`, `ledger_txns`, `ledger_entries`, `balances`, `events` |
| Outcomes | `ok`, `Unauthorized`, `SwapNotFound`, `NotCabalMember`, `SwapNotRetryable`, `InsufficientFunds`, `crash:after-create`, `crash:after-execute` |

1. Checks: signed in (`Unauthorized`), the swap exists (`SwapNotFound`), the caller is an active member of its cabal (`NotCabalMember`).
2. One transaction under `LockCabal`: the swap is retryable only if it is `failed`, has a `proposal_id` (not a cash-out sell), is the latest swap for that proposal, failed with `PriceMoved`, `NoRoute`, `JupiterUnavailable`, `SwapFailed` or `InsufficientFunds`, and no swap is live in the cabal. Otherwise `SwapNotRetryable`. The pot must hold the input now (`InsufficientFunds`).
3. `Open` with key `retry:<failed_swap_id>` in `created`, `Post` `treasury -> venue`, emit `trade.retry_requested`. Two members pressing retry at once get the same op: the second `Open` returns `Existing`.
4. From here the consumer runs steps 2 to 7 of flow 11.

**Money rules.** One retry per failed swap, forever, by key. A retry of the retry uses the new failed swap's id. The reserve and the one-live-swap rule are the same as flow 11. `crash:after-create` leaves a reserved, unsigned op that the confirm poller resumes. `crash:after-execute` settles once, as in flow 11.

## Flow 48: Force-resolve a stuck trade

**An operator settles a swap that is `stuck`, or `submitted` for more than 10 minutes. The command reads the chain first and refuses any resolution the chain contradicts.** TRA3.

| | |
| --- | --- |
| Command | `ForceResolveSwap` (`ops:ForceResolveSwap`, registered by trading as an ops command) |
| Emits | `trade.confirmed` or `trade.failed`, and `admin.action` (operator, swap id, resolution, reason, chain evidence) |
| Consumes | none |
| Writes | `money_ops` kind `swap`, `chain_txs`, `ledger_txns`, `ledger_entries`, `balances`, `events` |
| Outcomes | `ok`, `InvalidInput`, `SwapNotFound`, `SwapNotStuck`, `RPCUnavailable`, `crash:before-commit` |

1. Input: swap id, resolution (`confirmed` or `failed`), a reason. A missing reason or an unknown resolution is `InvalidInput`. Unknown swap is `SwapNotFound`. A swap that is not `stuck` and not `submitted` for over 10 minutes is `SwapNotStuck`.
2. Outside any transaction, run the same landing and expiry check the confirm poller uses ([ledger.md](ledger.md): finalized landing, same provider, `minContextSlot`, repeat check) (`RPCUnavailable`).
3. Refuse with `InvalidInput` when the chain disagrees: `failed` unless the chain transaction is `expired` under the expiry rule or failed on chain, `confirmed` unless it landed at finalized commitment.
4. One transaction under `LockCabal`: settle exactly as step 5 (landed, from the deltas, excess input from `treasury`) or step 6 (failed, reserve returned) of flow 11, from `submitted` or `stuck`. The guarded move from `stuck` or `submitted` means nothing is posted twice. Emit the trade event and `admin.action`. ops's `admin.audit` consumer writes `admin_actions`.

**Money rules.** The operator chooses only between outcomes the chain allows; the amounts always come from the chain. The guarded status move means a force-resolve racing the confirm poller settles once.
