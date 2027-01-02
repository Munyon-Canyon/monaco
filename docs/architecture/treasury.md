# Treasury: pot membership money

**Treasury turns a person's cash into shares of a pot and shares back into cash.** Fund, cash-out, the ops refund of a fund that never became shares, and the wind-down of a banned cabal. It also serves the pot and position reads (TRE2: activity comes from the ledger).

- Tables owned: none of its own. It writes `money_ops`, `chain_txs` and the ledger through `ledger/contract`, in its own transactions.
- Imports: `ledger/contract`, `market/contract` (latest prices), `identity/contract` (wallets), `funding/contract` (rent), `cabal/contract` (membership, pause and ban status, `MarkWoundDown`), `trading/contract` (sell events and the live-swap check).

## The contract other modules use

```go
package contract

type Pots interface {
    LockCabal(ctx, tx, CabalID) error
    Snapshot(ctx, tx, CabalID) (PotSnapshot, error)
}

type Balances interface {
    LockUser(ctx, tx, UserID) error
    Holding(ctx, tx, UserID) (Holding, error)
}
```

- `Pots.LockCabal` is the same advisory lock as `ledger/contract.Store.LockCabal`, offered here so governance and cabal need not import ledger. Governance takes it to void a proposal (flow 13a); trading re-reads the proposal under it before inserting a swap.
- `Pots.Snapshot`: USDC and units per asset in `treasury` and `venue`, total shares, pot value and the price time. It is advisory outside the lock: governance uses it for the proposal checks (flow 09), and trading re-checks under the lock.
- `Balances.LockUser` takes a per-user advisory lock, held to commit. Every transaction that credits or reserves a person's cash or shares takes it: deposit credit, fund, withdraw, payout landing, refund landing, failed-leg return.
- `Balances.Holding`: the person's USDC (`wallet + held`), shares per cabal, and whether any money op of theirs is not terminal. Identity's account delete (flow 01e) and cabal's leave (flow 04) read it inside their transaction after `LockUser`.
- The ops commands of flow 40 are registered by treasury in `module.go`, not called through ops.
- Money-op kinds it opens: `fund`, `cash_out`, `refund`. Chain-tx kinds: `fund`, `payout`, `refund`.

## Money rules for the whole module

- **Every share decision runs under `LockCabal`.** Mint, cash-out start, failed-leg return, refund and wind-down steps each take the pot lock first, read balances inside the same transaction, and post before commit ([ledger.md](ledger.md)).
- **Pot value is `treasury + venue` at the latest prices.** A price older than 150 s counts as missing. Market samples the Jupiter price API every minute (flow 18 in #8478), so prices track the on-chain token around the clock, not the stock market's hours. A pot with any held asset unpriced cannot mint.
- **Rounding goes toward the pot.** Mint and slices floor, as in the share math in [ledger.md](ledger.md).
- **Money arriving or leaving is outside pot value.** A landed fund waits in `inbound`, a leaving slice waits in `cashout`. Neither moves the price for anyone else.

## Flow 07: Fund cabal

**A member moves USDC from their cash into the pot. Shares are minted at the pot's value when the transfer lands, not when it is requested.**

| | |
| --- | --- |
| Commands | `FundCabal` (`POST /v1/cabals/{id}/fund`), the fund confirm poller `treasury.fund_confirm`, the mint settler `treasury.fund_settle` |
| Emits | `cabal.fund_submitted` (on broadcast), `cabal.funded` (shares minted), `cabal.fund_failed` (chain failed or expired, hold released) |
| Consumes | none |
| Writes | `money_ops` kind `fund`, `chain_txs` kind `fund`, `ledger_txns`, `ledger_entries`, `balances`, `events`, `relayer_sponsor_reservations` |
| Outcomes | `ok`, `InvalidInput`, `NotCabalMember`, `InsufficientFunds`, `CabalPaused`, `CabalBanned`, `PotValueZero`, `PrivyUnavailable`, `crash:after-sign`, `crash:before-commit`, `crash:after-broadcast` |

1. **Request.** Amount at least 1 USDC and at most 6 decimals (`InvalidInput`).
2. One transaction under `LockCabal` and `LockUser`, so a pause or ban cannot slip in between the checks and the hold: active membership (`NotCabalMember`; a banned person's memberships are suspended by `cabal.standing`, so they fail here), cabal or global pause (`CabalPaused`), ban (`CabalBanned`), a pot with shares outstanding and value zero (`PotValueZero`). Then `Open` with key `fund:<user_id>:<client_key>` in `created`; `Balance(user, wallet, USDC) >= X`, else `InsufficientFunds`; `Post` user `wallet -X`, user `held +X`.
3. Sign-save-broadcast from [ledger.md](ledger.md): transfer X USDC from the person's wallet to the pot wallet, Privy signs (`PrivyUnavailable` releases the hold at once when no `chain_txs` row exists), relayer co-signs, `SaveSigned`, move to `submitted`, emit `cabal.fund_submitted`, broadcast.
4. **Land.** One transaction: `MarkChain` to `landed`, `Post` user `held -X`, cabal `inbound +X`, move to `landed`. Then, in the same transaction, the mint step below.
5. **Mint** (also run by `treasury.fund_settle` each minute for every op still `landed`). Under `LockCabal`: if the cabal is banned, or the mint would floor to 0 shares, open the refund of flow 40 at once (`refund:<fund_op_id>`, no operator). If any held asset is unpriced, or the pot has shares and value zero, stop: the op stays `landed`. Else `shares = floor(X * total_shares / pot_value)` (or `X` when total is zero), `Post` cabal `inbound -X`, cabal `treasury +X`, cabal `issued -shares`, user `shares +shares`, move to `settled`, emit `cabal.funded`.
6. **Fail.** Chain failed, or expired under the expiry rule: `Post` user `held -X`, user `wallet +X`, move to `failed`, emit `cabal.fund_failed`.

**Money rules.** The pot value used for the mint is read under the lock in the mint transaction, after the USDC is in `inbound` and before it joins `treasury`, so the new money never prices itself. A fund that lands in a pause still mints: the money is already in the pot and a pause only refuses new requests. A fund that stays `landed` for 24 hours alerts ops, who refund it with flow 40. `crash:after-sign`: unsaved bytes were never sent, the lease expires, and the confirm poller re-signs on the same op. `crash:after-broadcast`: the bytes are saved, so the poller rebroadcasts them and never signs a second transfer. `crash:before-commit` at any step rolls back the status, the posting and the event together.

Status set for `fund`: `created`, `signing`, `submitted`, `landed`, `settled`, `failed`, `refunding`, `refunded`.

## Flow 14: Cash out

**A member gives up shares. Their slice of the pot leaves pot value at once, the stock part is sold, and they are paid what the sales actually raised (TRE1). Shares behind a sale that failed come back.**

| | |
| --- | --- |
| Commands | `CashOut` (`POST /v1/cabals/{id}/cashouts`), `CashOutPayouts` (consumer `treasury.cashout` on `trade.confirmed` and `trade.failed` for sell legs, consumer `treasury.cashout_payout` on `cashout.started` for a slice with no stock, and the payout confirm poller) |
| Emits | `cashout.started` (op id, user, shares, slice per asset), `cashout.completed` (payout landed, amount), `cashout.partial` (with the returned shares, emitted with `completed`), `cashout.failed` (every leg failed and no cash: all shares returned, nothing paid) |
| Consumes | `trade.confirmed`, `trade.failed` (trading, for swaps whose parent is a cash-out); `trading.cashout_sell` in trading consumes `cashout.started` |
| Writes | `money_ops` kinds `cash_out` (and, through trading, the child `swap` ops), `chain_txs` kind `payout`, `ledger_txns`, `ledger_entries`, `balances`, `events`, `relayer_sponsor_reservations` |
| Outcomes | `ok`, `InvalidInput`, `InsufficientShares`, `CashOutInProgress`, `CabalPaused`, `PriceUnavailable`, `PotValueChanged`, `PrivyUnavailable`, `RPCUnavailable`, `SwapFailed`, `crash:after-sign`, `crash:after-broadcast`, `crash:before-commit`, `crash:after-sell-request`, `crash:after-sell-confirm` |

1. **Request.** Checks: shares greater than zero (`InvalidInput`), `Balance(user, shares, shares:<cabal>) >= u` (`InsufficientShares`), no other live cash-out for this person and cabal (`CashOutInProgress`, backed by a partial unique index on `money_ops (user_id, cabal_id) WHERE kind = 'cash_out' AND status NOT IN ('completed', 'failed')`), pause (`CabalPaused`; a banned person may still cash out), and the pot value within 1% of the value the app showed, sent as `expected_value` (`PotValueChanged`, retryable). That check needs prices: while a held asset is unpriced it returns `PriceUnavailable`, and after 15 minutes unpriced the check is skipped. The slice is in units, so a dead price feed never traps a member's money.
2. **Start.** One transaction under `LockCabal` and `LockUser`. `Open` with key `cashout:<user_id>:<client_key>`. If the pot has a live swap (`venue` not zero), the op waits in `queued`: treasury's `treasury.trades` consumer starts it when that swap confirms or fails, and the `treasury.cashout_sweep` poller starts any `queued` op with no live swap. Otherwise:
   - slice per asset: cash `floor(u * treasury_usdc / total_shares)`, each stock `floor(u * treasury_units / total_shares)`;
   - `Post` user `shares -u`, cabal `issued +u` (the shares are gone at once); cabal `treasury -slice`, cabal `cashout +slice`, for each asset;
   - store the slice in `detail`, move to `selling` (or `paying` if the slice has no stock), emit `cashout.started`.
3. **Sell.** trading's `trading.cashout_sell` opens one child `swap` per stock in the slice ([trading.md](trading.md)). Each sells exactly the slice units out of `cashout` and, on landing, posts what it raised into `cashout`.
4. **Leg done.** `treasury.cashout` runs on each child's `trade.confirmed` or `trade.failed`; a child trading could not start is opened as `failed`, never `blocked`. A failed leg, under `LockCabal` and `LockUser`: the units re-enter the pot as a mint at current prices, `s = floor(leg_value_now * total_shares / pot_value)` with the pot valued before the units return; `Post` cabal `cashout -units`, cabal `treasury +units`, cabal `issued -s`, user `shares +s`. If a price is missing the units wait in `cashout` and the sweep retries; after 15 minutes it uses the last known price and alerts. The parent cannot reach `completed` while a return is pending. A `stuck` child holds the parent in `selling` until flow 48 resolves it. The parent moves `selling -> paying` only when the number of children equals the number of stock assets in `detail.slice`, every child is terminal, and every failed leg has returned. The `treasury.cashout_sweep` poller runs this step for any `selling` op that meets that test, and trading's `trading.cashout_sell_sweep` opens any missing child, so a dead delivery never strands a slice and an op with no children yet is never paid early.
5. **Pay.** The payout amount P is the USDC in `cashout` that belongs to this op tree (`Store.OpBalance(op, cashout, USDC)`): the cash slice plus every sale's proceeds. Sign-save-broadcast a transfer of P from the pot wallet to the person's wallet.
6. **Land.** `MarkChain` to `landed`, `Post` cabal `cashout -P`, user `wallet +P`, move to `completed`, emit `cashout.completed`, plus `cashout.partial` if any leg failed. With P zero (every leg failed and no cash) there is no transfer: move to `failed`, emit `cashout.failed`.
7. **Payout fails.** A failed or expired payout opens a new chain attempt on the same op after the expiry rule holds. It retries with backoff and alerts after 3 attempts. The money stays in `cashout`, owned by this op: it is never returned to the pot and never paid twice. `PrivyUnavailable` and `RPCUnavailable` at this step are retries, not results the person sees.

**Money rules.** The person is paid what landed in `cashout` for their op, never a quote (TRE1). Burning the shares and moving the slice out in one transaction keeps the price right for every other member while the sales run. Only the failed part returns, priced as a mint at the moment it returns, rounded toward the pot. `crash:after-sell-request`: the child swap exists with its key `sell:<cash_out_id>:<asset>`, so the redelivered `cashout.started` finds it and opens no second sell. `crash:after-sell-confirm`: the sale's proceeds are posted but the parent did not advance; the redelivered `trade.confirmed` advances it. `cashout.completed` is the "money arrived" push (NOT1) and is emitted only when the payout lands.

Status set for `cash_out`: `queued`, `selling`, `paying`, `signing`, `submitted`, `completed`, `failed`.

## Flow 40: Refund landed fund transfer

**An operator returns USDC that reached a pot but never became shares. It applies only to a fund stuck in `landed`, and only while it still cannot be priced.** TRE3: an ops command, no screen.

| | |
| --- | --- |
| Command | `RefundFundTransfer` (`ops:RefundFundTransfer`, registered by treasury as an ops command) and the refund confirm poller; the mint step opens the same refund with no operator for a banned cabal or a zero-share mint |
| Emits | `cabal.fund_refunded` (fund op id, refund op id, amount, signature), plus `admin.action` for the audit |
| Consumes | none |
| Writes | `money_ops` kinds `refund` and `fund`, `chain_txs` kind `refund`, `ledger_txns`, `ledger_entries`, `balances`, `events`, `relayer_sponsor_reservations` |
| Outcomes | `ok`, `NotFound`, `FundRefundNotLanded`, `FundRefundPriceable`, `FundRefundTreasuryLow`, `FundRefundRejected`, `FundRefundExpired`, `crash:after-sign`, `crash:after-broadcast`, `crash:before-commit` |

1. One transaction under `LockCabal`: the fund op must exist (`NotFound`) and be `landed` (`FundRefundNotLanded`). If the pot is priceable now, not banned, has value above zero, and the mint would give more than 0 shares, refuse with `FundRefundPriceable`: the settler will mint it. A pot with shares outstanding and value zero may always be refunded. If `Balance(cabal, inbound, USDC)` or the pot wallet's chain balance is below X, refuse with `FundRefundTreasuryLow` and alert.
2. `Open` the refund op with key `refund:<fund_op_id>`, guarded `Move` of the fund op `landed -> refunding`. The settler mints only `landed` ops, so it can no longer mint this one.
3. Sign-save-broadcast X USDC from the pot wallet back to the funder's wallet.
4. **Land.** `MarkChain` to `landed`, `Post` cabal `inbound -X`, user `wallet +X`, move the refund op to `settled` and the fund op to `refunded`, emit `cabal.fund_refunded`.
5. **Fail.** Chain failed: `FundRefundRejected`. Expired under the expiry rule: `FundRefundExpired`. Either way the refund op moves to `failed` and the fund op back `refunding -> landed`. Rerunning the command on the same fund op reuses the same refund op (its key is the fund op) and opens a new chain attempt.

**Money rules.** The refund is exactly X, the amount that landed, back to the wallet it came from. It never touches `treasury`, so the remaining members lose nothing. One refund per fund op, forever. The registry lists only `cabal.fund_refunded`; the `admin.action` audit event is added so every operator money action is in `admin_actions` (follow-up for the registry owner).

Status set for `refund`: `signing`, `submitted`, `settled`, `failed`.

## Wind-down of a banned cabal (consumer of flow 29)

**When a cabal is banned, treasury pays out every member in full and refunds every fund that never minted.** Flow 29 is owned by cabal; this is its `treasury.winddown` consumer.

- Consumes `cabal.banned`. Writes the same tables as flows 14 and 40.
- For each member with shares, one transaction under `LockCabal` and `LockUser`: a cash-out of all their shares with key `winddown:<cabal_id>:<user_id>:<round>`, skipping the pause and `expected_value` checks. Members are started one at a time under the lock, so the last one takes the whole remainder.
- A failed sell leg returns shares as in flow 14. When every cash-out of a round is terminal and shares are still outstanding, the next round starts for those members. After 3 rounds it alerts; the sweep keeps starting a new round every hour, so the pot always ends with no shares.
- For each fund op in `landed`, a refund as in flow 40 with key `refund:<fund_op_id>`, skipping the priceable check. A fund in `created` or `signing` with no `chain_txs` row is failed and its hold released. A fund `submitted` is refunded by the mint step when it lands, or fails under the expiry rule.
- A live trade is not cancelled: cash-outs queue behind it as in step 2 of flow 14.
- When shares outstanding are zero and every cash-out, refund and fund op of the cabal is terminal, the `treasury.winddown_sweep` poller calls `cabal/contract.Cabals.MarkWoundDown` in its final transaction, and cabal emits `cabal.wound_down` there.
- Bounces keep working after a ban: flow 08 runs in funding and does not read cabal status.
