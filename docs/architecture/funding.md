# Funding: wallets and the chain edge

**Funding owns every place money crosses between Monaco and the outside world for a person, and the bounce of money sent straight to a pot.** Deposits in (crypto and card), withdrawals out, direct transfers to pots sent back, SOL top-ups for rent, and the reconcile that checks the book against the chain.

- Tables owned: none of its own. Money tables (`money_ops`, `chain_txs`, ledger) are written through `ledger/contract`, and the wallet cursors through `identity/contract.Wallets` (identity owns `wallets`), all in funding's own transactions.
- Imports: `ledger/contract`, `market/contract` (is a mint listed, its latest price), `identity/contract` (wallets), `cabal/contract` (pause on a reconcile deficit), plus `platform`.
- Money-op kinds it opens: `deposit`, `onramp`, `bounce`, `withdraw`. Chain-tx kinds: `withdraw`, `bounce`, `topup`.

## The contract other modules use

```go
package contract

type TopUps interface {
    EnsureRent(ctx, Address) error
}
```

- Funding needs from `identity/contract.Wallets` (pending #8478): `Get(owner)`, `ByAddress(address)`, and `AdvanceCursor(tx, wallet, token_account, signature)`, a guarded write of one entry of `wallets.cursors` that runs in funding's transaction.
- `EnsureRent` is called by treasury and trading before they sign a transaction from a pot wallet that may need a new token account. It runs the top-up below and returns once the top-up has landed, or at once if none is needed.
- Funding needs one column on identity's `wallets`: `cursors` (jsonb: the last processed signature per token account of this wallet, collapse 5).
- Privy wallet export is turned off for every wallet. Monaco's server is the only signer, so every outflow is a `chain_txs` row.

## Money rules for the whole module

- **Only the chain credits money.** A webhook, a Privy status or the app never credits a balance. Funding posts a deposit only from a finalized transaction it read itself, using the token balance changes of that transaction.
- **Skip an inflow only when its sender already booked it.** Every transaction Monaco sends is saved in `chain_txs` before broadcast ([ledger.md](ledger.md)). An inflow is skipped only when its signature is in `chain_txs` with a kind whose landing posts to that same destination: `payout` and `refund` into a person wallet; `fund` and `swap` into a pot wallet. Any other inflow is a deposit (person) or a direct transfer (pot), even when it came from another Monaco wallet.
- **Scan token accounts, not the wallet.** A transfer into an existing token account does not list the owner wallet, so funding reads `getSignaturesForAddress` for each token account it tracks: the USDC account of a person, the USDC and each listed-stock account of a pot. A scan of the wallet address only finds new token accounts.
- **The cursor moves with the credit.** The token account's entry in `wallets.cursors` is updated in the same transaction as the money op for that signature. Signatures are processed oldest first. A crash replays from the last committed signature, and the request key absorbs the repeat.
- **USDC only for people.** A person's ledger tracks USDC. Any other mint sent to a person wallet is ignored: no op, no posting, and reconcile does not count it.

## Flow 05: Crypto deposit

**An RPC webhook says a wallet balance rose. Funding reads the chain and credits each new deposit exactly once.** FUN3: the webhook is the trigger, the `funding.deposit_watch` poller is the backstop.

| | |
| --- | --- |
| Commands | `ReceiveBalanceWebhook` (`POST /v1/webhooks/solana`), `CreditDeposit` (consumer `funding.credit_deposit` on `wallet.balance_rose`, and poller `funding.deposit_watch`) |
| Emits | `wallet.balance_rose` (webhook, payload: wallet id, address), `deposit.credited` (user id, amount, signature, op id) |
| Consumes | `wallet.balance_rose`: person wallets go to `funding.credit_deposit`, pot wallets to `funding.detect_external_deposit` (flow 08) |
| Writes | `events` (webhook); `money_ops` kind `deposit`, `ledger_txns`, `ledger_entries`, `balances`, `wallets.cursors`, `events` (credit) |
| Outcomes | `ok`, `Unauthorized` (bad webhook signature), `RPCUnavailable`, `crash:after-publish`, `crash:before-commit` |

1. `ReceiveBalanceWebhook` checks the provider's signature (constant-time), looks up each reported address with `identity/contract.Wallets.ByAddress`, and emits one `wallet.balance_rose` per known wallet. Unknown addresses are dropped. It writes nothing else and never trusts the amounts in the body.
2. `CreditDeposit(wallet)` reads the signatures of the person's USDC token account after its cursor from RPC (outside any transaction, `RPCUnavailable` is retried by the bus), keeps finalized ones only, and applies the skip rule above.
3. For each remaining signature with a positive USDC change on the person's token account, one transaction: `LockUser` (so an account delete cannot pass its balance check at the same moment), `Open` the op with key `deposit:<signature>:<token_account>` in status `credited`; if `Created`, `Post` user `external -X`, user `wallet +X`, and emit `deposit.credited`; move the cursor. If `Existing`, only the cursor moves.
4. The poller runs `CreditDeposit` for every person wallet every 60 s and on start, so a missed webhook delays a credit but never loses it.

**Money rules.** Credit once per `(signature, token account)`, forever (`request_key` is never swept). The amount is the finalized balance change, not the webhook. `crash:before-commit` rolls back op, posting, cursor and event together. `crash:after-publish` republishes the same event id, which JetStream and `event_deliveries` drop. `deposit.credited` drives the "money arrived" push (NOT1) in notify and the export in ops. The registry's `treasury.user_ledger` consumer is not needed: the posting happens here, in the credit transaction.

Status set for `deposit`: `credited` only. A deposit op is created already final.

## Flow 06: Card deposit

**Funding tracks a Privy card purchase so the app can show its progress. It never credits money: the USDC lands in the person's wallet and flow 05 credits it.** D1 and FUN1 keep the card onramp.

| | |
| --- | --- |
| Commands | `CreateOnrampSession` (`POST /v1/onramp/sessions`), `ExchangeOnrampToken` (`POST /v1/onramp/sessions/exchange`), `ReportOnrampStatus` (`PATCH /v1/onramp/sessions/{id}`) |
| Emits | `onramp.status_changed` (op id, user id, from, to) on every move |
| Consumes | none |
| Writes | `money_ops` kind `onramp` (status and `detail`: Privy session id, link token hash, link expiry), `events` |
| Outcomes | `ok`, `OnrampLinkInvalid`, `OnrampLinkExpired`, `OnrampInvalidTransition`, `Forbidden` |

- `CreateOnrampSession` opens the op with key `onramp:<user_id>:<client_key>` in `created`, stores the SHA-256 of a 32-byte one-time link token and a 15-minute link expiry, and returns the token once.
- `ExchangeOnrampToken` finds the op by token hash and moves `created -> opened`. A token whose op is past its expiry, or already `expired` without having been opened, returns `OnrampLinkExpired`. Any other status returns `OnrampLinkInvalid`. An unknown token returns `OnrampLinkInvalid`.
- `ReportOnrampStatus` accepts only `confirmed`, `submitted`, `cancelled`, `failed` from the owner (`Forbidden` for anyone else). Transitions: `created -> opened | expired`, `opened -> confirmed | submitted | cancelled | failed | expired`. Any other move returns `OnrampInvalidTransition`. A sweep in the deposit poller moves unopened ops past their expiry to `expired`.

**Money rules.** An onramp op has no ledger posting and no chain transaction. Its status is what the app reports and is never used to decide a balance. A person can see "submitted" while flow 05 has not yet credited; the app shows the credit only from `deposit.credited`.

## Flow 08: Bounce a direct transfer to a pot

**USDC or a listed stock token sent straight to a pot wallet goes back to its sender. It never counts as pot value and it never pauses the cabal.** FUN2.

| | |
| --- | --- |
| Commands | `DetectExternalDeposit` (consumer `funding.detect_external_deposit` on `wallet.balance_rose` for a pot wallet), `ReconcileTreasury` (poller `funding.treasury_reconcile`), `Bounce` (consumer `funding.bounce` on `cabal.external_deposit_detected`, and its confirm poller) |
| Emits | `cabal.external_deposit_detected` (op id, cabal id, asset, amount, sender), `cabal.external_deposit_bounced` (op id, signature) |
| Consumes | `wallet.balance_rose`, `cabal.external_deposit_detected` |
| Writes | `money_ops` kind `bounce`, `chain_txs` kind `bounce`, `ledger_txns`, `ledger_entries`, `balances`, `wallets.cursors`, `events`, `relayer_sponsor_reservations` (through `platform/relayer`) |
| Outcomes | `ok`, `Dust`, `UnknownAsset`, `BounceFailed`, `crash:before-commit`, `crash:after-sign`, `crash:after-broadcast` |

1. **Detect.** Read the finalized signatures of each of the pot's token accounts after its cursor, and apply the skip rule above. For each inflow, one transaction under `LockCabal`: `Open` the op with key `bounce:<signature>:<token_account>`, with the sender's token-account owner in `detail`.
   - Listed mint (USDC or a catalog stock) at or above the dust line: status `detected`, `Post` cabal `external -X`, cabal `quarantine +X`, emit `cabal.external_deposit_detected`.
   - Below the dust line (value under 0.01 USDC at the latest price): status `held`, same posting to `quarantine`, outcome `Dust`. It stays there and is never bounced: a bounce would cost more than it returns.
   - Mint not in the catalog: status `held`, no posting, outcome `UnknownAsset`. Reconcile counts listed mints only, so it does not see it.
2. **Bounce.** The `funding.bounce` consumer runs the sign-save-broadcast cycle from [ledger.md](ledger.md): lease, build a transfer of exactly X of that mint from the pot wallet to the sender, Privy signs, the relayer co-signs, `SaveSigned`, move to `submitted`, broadcast.
3. **Land.** The confirm poller, in one transaction under `LockCabal`: `MarkChain` to `landed`, `Post` cabal `quarantine -X`, cabal `external +X`, move the op to `bounced`, emit `cabal.external_deposit_bounced`.
4. **Fail.** A failed or expired chain transaction moves the op to `failed` with `BounceFailed` and alerts. The money stays in `quarantine`, outside pot value. The next reconcile tick opens a new chain attempt on the same op, at most 3 attempts, then it waits for an operator. The same tick starts any op still `detected` with no chain attempt, so a dead `funding.bounce` delivery never strands it.
5. **Reconcile.** Every 5 minutes, per pot wallet and listed mint: chain balance minus the cabal's `treasury + venue + inbound + cashout + quarantine`. A surplus rescans each token account from its cursor (the backstop for a missed webhook). The chain balance is read first, outside any transaction, together with the cabal's latest `cabal_seq`; the book side is then read under `LockCabal`, and the comparison counts only if `cabal_seq` has not moved, so a posting in between cannot fake a deficit. A deficit above the dust line on two ticks in a row alerts and calls `cabal/contract` to pause the cabal with reason `reconcile_deficit` (pending #8478), so no fund, trade or cash-out prices against money that is not there. Only a later clean tick clears a `reconcile_deficit` pause, and it clears no other pause reason. Flow 26's resume does not clear it (pending #8478), so a pot that is short on chain stays paused until it is made whole. The same poller checks each person wallet's USDC against `wallet + held`, and a surplus there runs `CreditDeposit`.

**Money rules.** Quarantine is never in pot value, so a direct transfer cannot move the share price, and detecting one never pauses the cabal or blocks a trade. The bounce amount is exactly what arrived; the relayer pays the fee and any rent for the sender's token account, inside the sponsor caps. `crash:after-sign` loses unsaved bytes, which were never sent; the lease expires and the next attempt signs again. `crash:after-broadcast` leaves the op `submitted` with saved bytes; the confirm poller rebroadcasts the same bytes and settles on landing. A bounce is never marked failed before the expiry rule holds.

Status set for `bounce`: `detected`, `signing`, `submitted`, `bounced`, `failed`, `held`.

## Flow 15: Withdraw to address

**A person sends USDC from their wallet to a Solana address after confirming that exact amount and address. The amount is held first and leaves the book only when the transfer lands.**

| | |
| --- | --- |
| Commands | `AuthorizeWithdrawal` (`POST /v1/me/withdrawals/authorizations`), `Withdraw` (`POST /v1/me/withdrawals`), and the withdraw confirm poller |
| Emits | `withdrawal.submitted`, `withdrawal.confirmed`, `withdrawal.failed` (op id, user id, amount, address, signature) |
| Consumes | none |
| Writes | `money_ops` kind `withdraw`, `chain_txs` kind `withdraw`, `ledger_txns`, `ledger_entries`, `balances`, `events`, `relayer_sponsor_reservations` |
| Outcomes | `ok`, `InvalidInput`, `InvalidAddress`, `WithdrawToOwnWallet`, `InsufficientFunds`, `PrivyUnavailable`, `ReauthRequired`, `StepUpRequired`, `StepUpMismatch`, `crash:after-sign`, `crash:before-commit`, `crash:after-broadcast` |

1. **Authorize.** Needs a Privy token issued in the last 5 minutes, else `ReauthRequired`. Validates the amount (`InvalidInput`: zero, negative, more than 6 decimals), the address (`InvalidAddress`: not a 32-byte base58 key, or any wallet `Wallets.ByAddress` knows, person or pot), and refuses the person's own wallet (`WithdrawToOwnWallet`). Opens the op with key `withdraw:<user_id>:<client_key>` in status `authorized`, with amount, address and `authorized_until = now + 10 min` in `detail`. Returns the op id as the authorization id.
2. **Withdraw.** Step-up is required when the address was never withdrawn to before, or the amount is over 1,000 USDC. Without an authorization id then, `StepUpRequired`. With one, in one transaction: a guarded `Move(authorized -> created)` whose `WHERE` matches the user, amount, address and `authorized_until > now`. No row moved: the op is read, and a different amount or address returns `StepUpMismatch`, a lapsed one returns `StepUpRequired`, an op already past `created` returns its current state (a replay). A withdrawal that needs no step-up opens the op straight in `created` with the request's own key.
3. In that same transaction, after `LockUser`: `Balance(user, wallet, USDC) >= X`, else `InsufficientFunds`. `Post` user `wallet -X`, user `held +X`.
4. Sign-save-broadcast: lease, build the USDC transfer (creating the destination token account if missing, rent paid by the relayer under the per-destination cap), Privy signs (`PrivyUnavailable`), relayer co-signs, `SaveSigned`, move to `submitted`, emit `withdrawal.submitted`, broadcast.
5. **Land.** `MarkChain` to `landed`, `Post` user `held -X`, user `external +X`, move to `confirmed`, emit `withdrawal.confirmed`.
6. **Fail.** The chain transaction failed, or expired under the expiry rule: `Post` user `held -X`, user `wallet +X`, move to `failed`, emit `withdrawal.failed`. `PrivyUnavailable` before any `chain_txs` row exists does the same at once: no bytes were saved, so none can be sent.

**Money rules.** A withdrawal can only spend `wallet`, never `held`, so two concurrent withdrawals or a fund and a withdrawal cannot both spend the same USDC: the `balances` CHECK refuses the second overdraft at commit. The hold is released only when no live chain attempt exists and the expiry rule holds. The authorization binds one amount and one address, and is consumed by the single guarded move. A banned person can still withdraw (flow 47). The registry's `treasury.withdrawal_ledger` consumer is not needed.

Status set for `withdraw`: `authorized`, `created`, `signing`, `submitted`, `confirmed`, `failed`.

## SOL top-ups (PLA2)

No flow of its own: it is a step inside the sends above and inside treasury and trading sends.

- `EnsureRent(address)`: if the wallet holds under 0.002 SOL, build a relayer-only transfer to 0.004 SOL, save it as `chain_txs kind = 'topup'` with `op_id` NULL, broadcast, and wait for landing. At most one live top-up per wallet (partial unique index on the destination in `detail`, or an advisory lock on the address). Over 3 top-ups per wallet in 24 hours refuses and alerts.
- No ledger posting: SOL is not in the book.
