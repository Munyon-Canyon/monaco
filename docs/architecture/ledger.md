# Ledger: one book, one request table, one chain table

**`ledger` owns the 5 money tables and exposes one store API. Funding, treasury and trading decide what money does; ledger records it so that no request runs twice, every transaction balances, and every signed transaction is saved before it is sent.** It owns no flow and emits no event. Its callers emit events in the same transaction.

Tables owned: `money_ops`, `chain_txs`, `ledger_txns`, `ledger_entries`, `balances`.

## The contract: nine calls, all inside the caller's transaction

**Every call takes the caller's `db.Tx`. Ledger never opens a transaction of its own, so a status change, its ledger posting and its outbox event commit together or not at all.**

```go
package contract

type Store interface {
    LockCabal(ctx, tx, CabalID) error
    LockUser(ctx, tx, UserID) error
    Open(ctx, tx, OpenOp) (Op, Opened, error)          // Opened: Created | Existing
    Move(ctx, tx, OpID, from, to OpStatus, Patch) (bool, error)
    Post(ctx, tx, Txn) error
    SaveSigned(ctx, tx, OpID, SignedTx) (ChainTxID, error)
    MarkChain(ctx, tx, ChainTxID, from, to ChainStatus, Landing) (bool, error)
    OpBalance(ctx, tx, OpID, Account, Asset) (money.Signed, error) // the op and its children only
    Retry(ctx, tx, OpID) (bool, error)                             // failed -> signing, guarded
}

type Reader interface {
    Balance(ctx, Owner, Account, Asset) (money.Signed, error)
    Balances(ctx, Owner) ([]Balance, error)
    Op(ctx, OpID) (Op, error)
    Live(ctx, kinds []OpKind, limit int) ([]Op, error)   // for each module's confirm poller
    Children(ctx, parent OpID) ([]Op, error)
    Activity(ctx, Owner, page) ([]TxnView, error)        // TRE2: cabal activity is derived from here
}

type Flows interface {
    Net(ctx, Owner, CabalID, from, to time.Time) (NetFlow, error)  // USDC in by fund, out by payout and refund
}
```

- `Flows` is for ranking (flows 19, 43): a return is pot value change minus net money in, per cabal or per person in a cabal.
- `Move` and `MarkChain` are guarded updates (`... WHERE id = $1 AND status = $from`). They return `false` when another caller already moved the row. The caller then reads the row and converges, it never retries the write blindly.
- `Open` inserts on the unique `request_key`. A second caller with the same key gets `Existing` and the stored row, so a replayed request resumes the first one. `Open` also compares the stored amount, asset, cabal and destination with the new request and returns `IdempotencyKeyReused` when they differ, so a key reused after the 24-hour sweep never answers for a different request. A replay of an op that ended `failed` returns that failure and starts nothing, `Open` never changes the status of an existing op. A new chain attempt on a failed op is the explicit `Retry`, a guarded `Move(failed -> signing)`, called only by the owner's own retry path: the flow 40 command and the mint step's auto-refund (`refund`), the reconcile tick up to 3 attempts (`bounce`). A `swap` sell is never retried: its `failed` is terminal and always means the leg returns to the pot.

## `money_ops`: one row per money request, keyed forever

**The `request_key` unique index is the guard against doing a money request twice. It is never swept.** HTTP idempotency keys (`platform`) expire after 24 hours. `request_key` does not, so a replay after the sweep still finds the first request.

| Column | Notes |
| --- | --- |
| `id` | uuid, database default |
| `kind` | enum `op_kind`: `deposit`, `bounce`, `onramp`, `fund`, `withdraw`, `cash_out`, `swap`, `refund` |
| `status` | enum `op_status`. Allowed values per kind are a CHECK, transitions are a table in `domain` |
| `request_key` | text, UNIQUE. Built by the caller, see below |
| `parent_id` | NULL FK `money_ops`. A cash-out sell is a `swap` whose parent is the `cash_out` |
| `user_id`, `cabal_id` | NULL FKs. CHECK per kind which must be set |
| `asset`, `amount`, `units` | the requested amounts |
| `lease_until`, `lease_token` | NULL. Set by the move to `signing`; another worker may take the op over only after `lease_until` passes, with a new token |
| `detail` | jsonb, parsed into a typed struct per kind at the read site (quote, sell legs, destination address, failure code) |
| `created_at`, `updated_at`, `settled_at` | |

- Unique `(parent_id, kind)` is not enough for sells, so there is a partial unique index on `(parent_id, asset) WHERE kind = 'swap' AND status <> 'failed'`: one live sell per asset per cash-out.
- Partial unique index on `(user_id, cabal_id) WHERE kind = 'cash_out' AND status NOT IN ('completed', 'failed')`: one live cash-out per person per pot.
- `OpBalance` sums the entries whose transaction belongs to the op or one of its children. It is how a cash-out finds its own payout inside the shared `cashout` account.
- The status set of each kind is listed in that kind's module doc.
- The old `refund` lived on `fund_transfers`. It is a kind here so an ops refund is its own request with its own key (flow 40).

**Request keys.** Each money module builds its keys in one function, so the shape is reviewable in one place.

| Kind | Key | Set by |
| --- | --- | --- |
| deposit | `deposit:<tx_signature>:<token_account>` | funding, from the chain read |
| bounce | `bounce:<tx_signature>:<token_account>` | funding |
| onramp | `onramp:<user_id>:<client_key>` | funding, from the header |
| withdraw | `withdraw:<user_id>:<client_key>` | funding, from the `Idempotency-Key` header |
| fund | `fund:<user_id>:<client_key>` | treasury, from the header |
| cash_out | `cashout:<user_id>:<client_key>`, or `winddown:<cabal_id>:<user_id>:<round>` | treasury |
| refund | `refund:<fund_op_id>` | treasury (ops command) |
| swap | `proposal:<proposal_id>`, `retry:<failed_swap_id>`, `sell:<cash_out_id>:<asset>` | trading |

## `chain_txs`: sign, save, then broadcast

**A signed transaction is committed to `chain_txs` before any process sends it. A transaction that was never saved is never sent.** This is the rule that makes every crash point below recoverable.

| Column | Notes |
| --- | --- |
| `id`, `op_id` | `op_id` NULL FK `money_ops`. NULL only for `kind = 'topup'` |
| `kind` | enum: `fund`, `withdraw`, `payout`, `bounce`, `refund`, `swap`, `topup` |
| `status` | enum `chain_status`: `signed`, `sent`, `landed`, `failed`, `expired` |
| `signed_tx`, `signature` | bytes and base58. `signature` UNIQUE |
| `last_valid_block_height` | from the blockhash the transaction was signed with |
| `landed_slot`, `deltas` | set on `landed`: the token balance changes read from the confirmed transaction |
| `error` | set on `failed` |

- Partial unique index `(op_id) WHERE status IN ('signed', 'sent', 'landed')`: at most one live attempt per request. A second signer's `SaveSigned` fails on it, and that signer drops its bytes unsent.
- Per-kind CHECKs replace the single-row CHECKs the old per-kind tables had. Example: `kind = 'swap'` requires `op_id` to point at a `swap` op. The crash tests are written per kind, not per table.

**The send and confirm cycle.** Used by every money flow. Transactions are never held open across a network call.

1. In a transaction: take the signing lease (`Move` the op to `signing` with `lease_until` and a fresh `lease_token` from the database), commit.
2. Build and sign outside any transaction (Privy signs the wallet side, the relayer co-signs as fee payer).
3. In a transaction: `SaveSigned`, which inserts the `chain_txs` row only if the op is still `signing` with this `lease_token` and moves it to `submitted` in the same statement; write the outbox event, commit. If the guard fails (the op was failed, released or taken over meanwhile) the transaction rolls back and the bytes are dropped unsent. Crash point `after-sign` sits between 2 and 3.
4. Broadcast the saved bytes. Crash point `after-broadcast` sits after it.
5. The owning module's confirm poller reads `Live` ops, rebroadcasts the same bytes while the blockhash is valid, and asks the chain for the signature.
6. On landing at **finalized** commitment only (a confirmed status is not a landing): in one transaction `MarkChain(sent|signed -> landed)`, post the ledger transaction from the observed `deltas`, `Move` the op, write the event.

**The expiry rule.** A chain transaction becomes `expired` only when the current finalized block height is above `last_valid_block_height` **and** `getSignatureStatuses` with history search returns nothing for the signature. Both reads go to the same provider, the status read carries `minContextSlot` set to the slot of the height read, and the "nothing" answer must repeat on a second check at least 30 s later. `last_valid_block_height` comes from a blockhash fetched at finalized commitment. Only then may the caller release a hold or open a new attempt. A transaction that is still unknown before that height stays `sent`. This is what stops a payout being made twice when the first one was slow.

## The ledger: double-entry, one book, balanced per asset

**Every `ledger_txns` row has entries whose amounts sum to zero for each asset. A deferred constraint trigger checks it at commit, and `domain.NewTxn` checks it before the insert.** Two checks, because the single book replaced two (DB target 24, collapse 1), and a bug in one check must not mix money between people and pots.

`ledger_txns`: `id`, `op_id` (FK, NOT NULL), `kind`, `cabal_id` NULL, `cabal_seq` NULL (per-pot sequence, assigned under `LockCabal`, UNIQUE with `cabal_id`), `created_at`.

`ledger_entries`: `txn_id`, `owner_kind` (`user`, `cabal`), `owner_id`, `account`, `asset`, `amount` (signed numeric(38,0), never zero).

**Accounts.** Enum `ledger_account`. Assets are a mint address, or `shares:<cabal_id>`.

| Owner | Account | Holds | In pot value |
| --- | --- | --- | --- |
| user | `wallet` | USDC in the person's wallet, free to spend | |
| user | `held` | USDC reserved by an in-flight fund or withdrawal | |
| user | `shares` | the person's shares of one cabal | |
| user | `external` | the outside world, seen from the person (may go negative) | |
| cabal | `treasury` | USDC and stock tokens the pot owns | yes |
| cabal | `venue` | USDC or tokens reserved by the pot's own in-flight swap | yes |
| cabal | `inbound` | USDC from a fund transfer that landed but has not become shares | no |
| cabal | `cashout` | a leaving member's slice: cash, tokens being sold, sale proceeds | no |
| cabal | `quarantine` | USDC or tokens sent straight to the pot, waiting to bounce | no |
| cabal | `issued` | the mirror of all shares held (always the negative of the total) | no |
| cabal | `external` | the outside world, seen from the pot (may go negative) | no |

- `balances` holds one row per (owner_kind, owner_id, account, asset), updated in the same statement batch as the entries. CHECK `amount >= 0` unless the account is `external` or `issued`. An overdraft is then a database error, not a silent negative.
- **Pot value** is `treasury + venue`, each asset valued at the latest market price. `inbound`, `cashout` and `quarantine` are excluded, so money that is arriving, leaving or bouncing never moves the share price.
- **Reconcile rule.** Checked on finalized balances, skipping a wallet with a live op or an unread signature. For each pot wallet and listed mint, the on-chain balance equals the sum of that cabal's `treasury + venue + inbound + cashout + quarantine`. For each person and USDC, the on-chain balance equals `wallet + held`. funding's reconcile poller checks both (flow 08).
- **Share rule.** For each cabal, the sum of every `shares` balance equals minus `issued`. A property test and the replay check assert it.

## `LockCabal`: one pot's money decisions run one at a time

**`LockCabal` takes `pg_advisory_xact_lock` on a key derived from the cabal id. Every transaction that reads a pot's balances to decide an amount takes it first.** It is released at commit, so it is never held across a chain call. TRA2 names this lock; it is an advisory lock rather than a `cabals` row lock so ledger does not write or lock a table cabal owns.

Callers that must take it: fund request and mint, refund, cash-out start, cash-out leg settle, swap checks and insert, swap settle, bounce detect and land, reconcile, governance's void (through `treasury/contract.Pots.LockCabal`, the same lock). It also assigns `cabal_seq`.

`LockUser` is the per-person advisory lock, taken by every transaction that credits or reserves a person's cash or shares, and by identity's account delete through `treasury/contract.Balances.LockUser`. Lock order is always cabal, then user: `LockCabal` returns an error if `LockUser` was already taken in the same transaction, so the wrong order fails loudly in tests instead of deadlocking.

## Share math rounds toward the pot

**Every division rounds so the remaining members never lose a unit.** Integer math only (`platform/money.MulDiv` floors, `MulDivCeil` rounds up). No floats: the `float-in-money` lint fails the build.

- **Mint** on fund: `shares = floor(amount * total_shares / pot_value)`. The first fund into a pot with zero shares mints `shares = amount` (1 share unit per USDC micro). Pot value zero with shares outstanding refuses with `PotValueZero`.
- **Cash-out slice** for `u` shares: cash `floor(u * pot_usdc / total_shares)`, and per stock `floor(u * pot_units / total_shares)`.
- **Shares returned** when a sell leg fails: the leg's units re-enter the pot as a mint at current prices, `floor(leg_value_now * total_shares / pot_value_without_the_leg)`, under `LockCabal`. With zero shares outstanding it mints `leg_value_now` shares, as a first fund does. Start prices are not used: funds and trades between start and failure change what a share is worth. If a price is missing, the units wait in `cashout` and the return retries; after 15 minutes it uses the last known price and alerts.
- **Zero shares** is never minted: a mint that would floor to 0 refunds the money instead ([treasury.md](treasury.md)).
- **Payout** is what landed in `cashout` for that op: the cash slice plus what each sale actually raised (TRE1), never the quoted value.

## Replay and crash tests are part of the module

**`ledger` ships the checks every money test reuses.**

- `Replay`: rebuilds `balances` from `ledger_entries` and compares row by row. Run after every money flow test and every crash test.
- `Invariants`: the balanced-per-asset rule, the share rule, the non-negative rule, one live chain attempt per op, and no `money_ops` row in a terminal status with a live chain transaction.
- Property tests generate random sequences of fund, trade, cash-out and failure, run them against the fake chain, and assert the invariants after each step.
- These helpers live in `ledger/contract/ledgertest`, not in `testkit`, because `testkit` imports no module.

## Flows

Ledger owns no flow in `packages/flows`. Its rules are the money rules of flows 05, 07, 08, 11, 12, 14, 15, 40 and 48, written in their module docs.
