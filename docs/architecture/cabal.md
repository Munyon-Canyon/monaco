# Cabal

**Cabal owns the group: `cabals` and `cabal_members`.** It creates a cabal with its rules, pot wallet and join code, lets people in by code or by handle invite, lets them leave, and gives operators pause and ban. Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## Tables

- **`cabals`.** Name, picture key, creator id, `join_code` (unique, 8 characters, no look-alike letters), rules (`join_mode` open or by request, `voter_mode`, `threshold`, `proposal_expiry`, `slippage_bps`, `max_trade_bps`), lifecycle (`status` active, winding_down or closed, `banned_at`, `wind_down_started_at`, `closed_at`) and pause (`pause_reasons`, a set of the enum `ops`, `reconcile_deficit`, `swap_stuck`; `paused_at`, `paused_by`, `pause_note`). A cabal is paused while `pause_reasons` is not empty or the global key is set. Treasury closes a wound-down cabal through `contract.Cabals.MarkWoundDown`.
- **`cabal_members`.** One row per person per cabal. `role` creator or member (CAB2). `status` invited, requested, active, removed or expired. `invited_by`, `expires_at` for invites, `joined_at`, `last_seen_at` (the chat read cursor, written by social through `contract.Members.MarkSeen`).
- **Joining.** Only by code or by a creator's handle invite (CAB4).

## Flows

### 02 Create cabal

- **Command.** `POST /v1/cabals` runs `CreateCabal`.
- **Steps.** Validate name and rules (`InvalidInput`). Create the pot's Privy wallet, with the request's idempotency key as Privy's key (`PrivyUnavailable`). Then one transaction: insert the cabal with a fresh join code, insert the creator as an active member, attach the pot wallet through `identity/contract.Wallets.AttachPotWallet`, write the event.
- **Emits.** `cabal.created`. Consumed by `cabal.hints` (tells open apps to refresh), `social.feed` (a `cabal_created` feed item), ops `analytics`.
- **Writes.** `cabals`, `cabal_members`, `wallets` (through identity), `events`.
- **Money.** None moves. The pot wallet exists before the cabal row is visible, so the first fund always has a wallet. A crash before commit (`crash:before-commit`) leaves a Privy wallet the retry reuses.

### 03 Invite by handle and decide requests

- **Commands.** `POST /v1/cabals/{id}/invites` runs `InviteMember`. `POST /v1/cabals/{id}/access-requests/{user_id}/decision` runs `DecideAccess`. `DELETE /v1/cabals/{id}/access-requests/{user_id}` runs `RevokeAccess`. `poller:cabal.invite_expiry` runs `ExpireInvites`.
- **Invite.** Creator only (`NotCabalCreator`). Finds the person by handle (`UserNotFound`), refuses a member (`AlreadyMember`), an open row (`RequestPending`), a banned cabal (`CabalBanned`) and a pair with a block either way (`identity/contract.Blocks`). Writes an `invited` row with `expires_at` 7 days out.
- **Decide.** The side that did not start the row decides. The invitee accepts or declines an `invited` row. The creator approves or denies a `requested` row. Anything not pending is refused (`AccessRequestNotPending`); an invite past `expires_at` is refused (`InviteExpired`). Approve or accept sets `active` and `joined_at`.
- **Revoke.** The side that started the row withdraws it: the creator cancels an invite, the requester withdraws a request (`CannotRevokeAccess` otherwise).
- **Expire.** Every minute, `invited` rows past `expires_at` become `expired` in one guarded update.
- **Emits.** `cabal.access_requested`, `cabal.access_decided`, `cabal.member_joined`. Consumed by `cabal.hints.*`, `social.feed.joined` (a `member_joined` feed item), ops `analytics`.
- **Writes.** `cabal_members`, `events`.
- **Money.** None. A new member holds no shares until they fund.

### 04 Leave cabal

- **Command.** `DELETE /v1/cabals/{id}/members/me` runs `LeaveCabal`. Body may name a successor.
- **Rules.** Refused for a non-member (`NotCabalMember`). Refused while the person's stake is worth a cent or more at the live price (`LeaveHoldsShares`), read from `treasury/contract.Balances` and `market/contract.Prices` (`PriceUnavailable`). The last member cannot leave while the pot holds value (`LeaveLastMemberPotNotEmpty`). A creator who leaves passes the role to the named successor, who must be an active member (`InvalidInput`). With none named, it goes to the longest-standing active member who is not banned (CAB3).
- **Emits.** `cabal.member_left`, and `cabal.updated` when the creator changed. Consumed by `cabal.hints.*`, `social.realtime_revoke.left` (drops live chat access), ops `analytics`.
- **Writes.** `cabal_members` (`removed`, and the successor's `role`), `cabals.creator_id`, `events`.
- **Money.** The member must cash out first. Leaving never moves money and never drops shares on the floor.

### 26 Pause and resume

- **Commands.** `POST /v1/admin/cabals/{id}/pause` and `/resume` run `PauseCabal` and `ResumeCabal`. `POST /v1/admin/pause` and `/resume` run `PauseAll` and `ResumeAll`. Admin only, reason required.
- **Rules.** One cabal: pause adds the `ops` reason with `paused_by` and `pause_note` (`AlreadyPaused`). Resume removes `ops` and `swap_stuck` (`NoOpsPause` if neither is set). Resume never clears `reconcile_deficit`: only funding's clean reconcile does, through `contract.Cabals.ClearPause`, so a pot short on chain stays paused until it is whole. All cabals: set or clear the `global_pause` key through `ops/contract.Settings`.
- **Emits.** `cabal.paused`, `cabal.resumed`, `admin.action`. Consumed by `cabal.hints.*`, ops `admin.audit`.
- **Writes.** `cabals`, `ops_settings` (through ops), `events`.
- **Money.** A pause stops funding, trades and cash-outs. Each money command reads `contract.Cabals.Paused(id)`, which folds in the global key, inside its own transaction. Funding pauses with `reconcile_deficit` and trading with `swap_stuck`, through `contract.Cabals.Pause`. Withdrawals from a person's own cash are not paused by a cabal pause. A ban's wind-down sells and payouts skip the pause check, so a paused cabal can still be wound down.

### 29 Ban cabal

- **Command.** `POST /v1/admin/cabals/{id}/ban` runs `BanCabal`. Admin only, reason required, one operator (OPS1).
- **Rules.** Only an active cabal (`CabalNotActive`). Sets `banned_at`, `status = winding_down`, `wind_down_started_at`.
- **Emits.** `cabal.banned` and `admin.action` at the ban. Consumed by `social.feed.cabal_banned` (hides the cabal's posts), `treasury.winddown` (sells the holdings and pays every member), ops `admin.audit`. `cabal.wound_down` at the end, when treasury calls `contract.Cabals.MarkWoundDown`, which sets `status = closed` and `closed_at` in treasury's final transaction.
- **Writes.** `cabals`, `events`.
- **Money.** Cabal moves none. Treasury's wind-down starts on `cabal.banned`; treasury owns the sells, the payouts and the retry rounds, and ends with `MarkWoundDown` once no shares are left. Members are paid what the sales raised (TRE1).

### 41 Join with a code

- **Commands.** `GET /v1/join-codes/{code}` runs `PreviewJoinCode`. `POST /v1/join-codes/{code}/join` runs `JoinCabal`.
- **Rules.** Unknown code (`JoinCodeUnknown`), banned cabal (`CabalBanned`), already a member (`AlreadyMember`), open request (`RequestPending`). Rate limited per user and per IP to stop code guessing (`RateLimited`). An open cabal adds an `active` row. A by-request cabal adds a `requested` row for the creator to decide in flow 03.
- **Emits.** `cabal.member_joined` or `cabal.access_requested`. Consumed by `cabal.hints.*`, `social.feed.joined`, ops `analytics`.
- **Writes.** `cabal_members`, `events`.
- **Money.** None.

### 42 Edit cabal

- **Commands.** `PATCH /v1/cabals/{id}` runs `UpdateCabal`. `PUT` and `DELETE /v1/cabals/{id}/picture` run `SetCabalPicture` and `RemoveCabalPicture`.
- **Rules.** Creator only (`NotCabalCreator`). Rules change here (CAB1). Open proposals keep their rules snapshot (governance flow 09). Pictures go to `platform/storage` first (`PhotoInvalid`, `StorageUnavailable`).
- **Emits.** `cabal.updated`. Consumed by `cabal.hints.updated`.
- **Writes.** `cabals`, `events`.
- **Money.** A lower `max_trade_bps` applies to new proposals only; trading checks each proposal's own snapshot.

## Consumers

- **`cabal.hints`.** On cabal events, publishes a small "refresh cabal X" message to the cabal's Ably channel through `platform/realtime`. It carries ids only, never balances.
- **`cabal.standing`.** On `user.deleted` and on a ban in `user.account_status_changed`: a deleted person's rows become `removed`; a deleted or banned creator's role passes per CAB3. A banned person keeps their membership so they can cash out.

## Contract

- **Events.** `cabal.created`, `cabal.updated`, `cabal.access_requested`, `cabal.access_decided`, `cabal.member_joined`, `cabal.member_left`, `cabal.paused`, `cabal.resumed`, `cabal.banned`, `cabal.wound_down`.
- **`Cabals`.** `Cabal(id)`, `Cabals(ids)`, `Rules(id)`, `Paused(id)`, `Status(id)`, `Pause(tx, id, reason)`, `ClearPause(tx, id, reason)` (funding and trading), `MarkWoundDown(tx, id)` (treasury).
- **`Members`.** `IsMember(cabal, user)`, `Members(cabal)`, `VoterSet(cabal)`, `CabalsOf(user)`, `MarkSeen(cabal, user, at)`.
- **Imports.** Platform, `identity/contract`, `treasury/contract`, `market/contract`, `ops/contract`.
