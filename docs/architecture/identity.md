# Identity

**Identity owns people: `users`, `wallets`, `device_tokens` and `user_blocks` (DB3).** It signs people in with a Privy token, sets the handle and profile, deletes accounts and bans people. It keeps no session state. A request is signed in while its Privy token is valid, and Privy tokens expire after one hour (IDE2).

The module shape below applies to every module.

## Every module has the same shape

**A module exposes one public package, `contract`. Everything else in the module is internal to it.**

```
apps/backend/internal/modules/<module>/
  module.go     wiring: routes, consumers, pollers, ops commands
  contract/     public: event types and subjects, API request and response types, reader and writer interfaces
  domain/       pure rules and types, no I/O
  app/          commands, queries, consumers, pollers
  store/        SQL queries and sqlc output for the tables this module owns
  http/         route handlers, parse and validate at the boundary
```

- **Import rule.** A module imports platform packages, its own packages, and the `contract` package of another module. It never imports another module's `domain`, `app`, `store` or `http`. `contract` imports only platform packages, never its own module's `domain`. `testkit` imports no module.
- **One writer per table.** Each of the 28 tables has one owning module, and only that module's `store` writes it. Another module that must change a row calls a method on the owner's `contract`. The method joins the caller's transaction, carried in `ctx` by `platform/db`.
- **Calls between modules.** A module reads another module through an interface in that module's `contract`. The one exception is ranking's `leaderboard` materialized view, which reads `value_points`, `ledger_entries` and `balances` in SQL and never writes them ([ranking.md](ranking.md)). `cmd/api` passes the implementation in when it wires modules. Tests pass fakes.
- **Events.** A command writes its rows and its outbox event in one transaction. Consumers run off NATS, and each consumer dedupes on the event id in `event_deliveries`. Every consumer is safe to run twice.
- **Idempotent requests.** Every mutating route takes an `Idempotency-Key`. `platform/idem` stores the response in `idempotency_keys` and replays it on a retry. A natural unique key backs the same guarantee where one exists (a follow, a ballot, a notification).
- **Errors.** `platform/errs` holds the error type and the generic codes. Each module declares its own codes in `contract/errors.go`, each with one generic class. The outcome names in `packages/flows` are those codes.

## Tables

- **`users`.** Handle (unique, not reserved), display name, photo key, `is_admin` (OPS1 single operator), `banned_at`, `deleted_at`, `push_off push_kind[]` (written only through `contract.Users.SetPushOff`, called by notify).
- **`wallets`.** One row per person and one per cabal pot (`owner_kind`, `user_id` or `cabal_id`, `privy_wallet_id`, `address`, `cursors jsonb`). `cursors` holds the last processed signature per token account of the wallet. Cabal creates the pot row through `contract.Wallets.AttachPotWallet`. Funding moves one token account's cursor through `contract.Wallets.AdvanceCursor`, in the same transaction as the money op for that signature. Signing code looks a wallet up by owner, never by address alone.
- **`device_tokens`.** APNs token (unique), user, APNs environment, `last_seen_at`. Many rows per person. Notify's flow 24 writes them through `contract.Devices`.
- **`user_blocks`.** Blocker, blocked. Kept apart from mutes (DB2), because a block hides both ways and ends follows. Social's flow 20a writes them through `contract.Blocks`.

## Flows

### 01 Sign in

- **Command.** `POST /v1/auth/sign-in` runs `SignIn`.
- **Steps.** Verify the Privy token (`platform/auth`). Refuse a login method other than the allowed ones (`LoginMethodNotAllowed`) and a deleted account (`AccountDeleted`). Insert the user if new. Create the Privy Solana wallet if the user has none, with the user id as Privy's idempotency key, then insert the `wallets` row.
- **Emits.** `user.created`, only when the user row is new. Consumed by ops `analytics`.
- **Writes.** `users`, `wallets`, `events`.
- **Money.** None moves. The wallet call happens before the transaction and is idempotent, so a crash before commit (`crash:before-commit`) leaves a Privy wallet that the retry finds and reuses.

### 01a Set handle

- **Command.** `PUT /v1/me/handle` runs `SetHandle`. Onboarding is done once a handle is set (IDE1).
- **Rules.** Lowercase, length and charset check (`HandleInvalid`), reserved list (`HandleReserved`), unique index (`HandleTaken`). No change limit (IDE4).
- **Emits.** `user.profile_updated`. Consumed by `social.feed.profile_updated`.
- **Writes.** `users`, `events`.
- **Money.** None.

### 01e Delete account

- **Command.** `DELETE /v1/me` runs `DeleteAccount`.
- **Rules.** Refused while the person holds shares in any cabal (`AccountHasPositions`) or has cash (`AccountHasBalance`). Also refused while any money operation of theirs is still in flight (`AccountHasPositions`), so a failed fund or cash-out cannot refund onto a tombstone. All three come from `treasury/contract.Balances` inside the transaction. The row is kept as a tombstone: `deleted_at` set, handle and profile cleared, so ledger rows still resolve.
- **Emits.** `user.deleted`. Consumed by `social.realtime_revoke.deleted` (drops live chat access), `cabal.standing.deleted` (removes memberships and passes any creator role per CAB3), `notify.disable_devices_user_deleted` (deletes device tokens through `contract.Devices`).
- **Writes.** `users`, `events`.
- **Money.** The balance check and the tombstone share one transaction. `treasury/contract.Balances.LockUser` must hold the person's balance rows until commit, so a deposit credited at the same moment cannot land on a deleted account. A deposit to a deleted account's address after that is funding's case to handle, not identity's.

### 23 Profile edit

- **Command.** `PATCH /v1/me` runs `UpdateProfile`. Changes the display name (`DisplayNameInvalid`).
- **Emits.** `user.profile_updated`. Consumed by `social.feed.profile_updated`.
- **Writes.** `users`, `events`.
- **Money.** None.

### 23a Profile photo

- **Command.** `POST /v1/me/profile-photo` runs `UploadProfilePhoto`.
- **Rules.** Type and size check (`PhotoInvalid`). Upload to `platform/storage` first (`StorageUnavailable`), then save the key. Rate limited per user (`RateLimited`).
- **Emits.** `user.profile_updated`. No consumer.
- **Writes.** `users`, `events`.
- **Money.** None.

### 47 Ban user

- **Command.** `POST /v1/admin/users/{id}/ban` runs `BanUser`; `POST /v1/admin/users/{id}/unban` runs `UnbanUser`. Admin only, reason required (`ReasonRequired`, `AdminForbidden`).
- **Rules.** Sets or clears `users.banned_at` (`AlreadyBanned`, `NotBanned`). A banned person cannot propose, vote, fund or comment. Each of those commands reads `contract.Users.Standing`. Cash out and withdraw stay open.
- **Emits.** `user.account_status_changed` and `admin.action`. Consumed by `cabal.standing` (passes a banned creator's role per CAB3), `governance.ban_voids` (voids the person's open proposals), ops `admin.audit`.
- **Writes.** `users`, `events`.
- **Money.** None moves. A ban never blocks a person from getting their own money out.

## Contract

- **Events.** `user.created`, `user.profile_updated`, `user.deleted`, `user.account_status_changed`.
- **`Users`.** `Profile(ids)`, `ByHandle(handle)`, `Standing(id)` (active, banned, deleted), `IsAdmin(id)`, `SetPushOff(id, kinds)`, `PushOff(ids)`, `SetAdmin(id, on)`, `CreateDevUser()`, `DeleteDevUser(id)` (the last three for `monacoctl`).
- **`Devices`.** `Register(user, token, env)`, `Remove(token)`, `TokensOf(users)`, `DeleteFor(user)`. Used by notify.
- **`Blocks`.** `Block(a, b)`, `Unblock(a, b)`, `IsBlockedEither(a, b)`, `BlockedBy(user)`. Written by social; read by cabal, notify, ranking and social.
- **`Wallets`.** `UserWallet(id)`, `PotWallet(cabalID)`, `AttachPotWallet(cabalID, privyID, address)`, `Get(owner)`, `ByAddress(address)`, `AdvanceCursor(tx, wallet, token_account, signature)` (a guarded write of one `cursors` entry).
- **Imports.** Platform, plus `treasury/contract` (balances for delete). `admin.action` uses `platform/events.AdminAction`.
