# Notify

**Notify owns pushes: `notifications`.** It registers phones (the `device_tokens` rows belong to identity), turns events into pushes for the people who should get them, and sends each push once. Each of the five push kinds has its own switch (NOT2, NOT3). Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

## Tables

- **`notifications`.** One row per push per person. `kind` is the enum `push_kind` (`proposal_opened`, `vote_closing`, `trade_done`, `money`, `replies`). `source_id` is the event id, or a derived id for reminders. `UNIQUE (source_id, user_id, kind)` is the send-once guard. `status` pending, sent or failed; `sent_at`, `error`.
- **Switches.** `users.push_off push_kind[]`, owned by identity and written through `identity/contract.Users.SetPushOff`. An empty array means every switch is on.

## How a push is sent

1. A consumer maps an event to recipients and one `push_kind`.
2. It drops the actor, anyone who switched the kind off, and anyone with a block either way with the actor (`identity/contract.Blocks.IsBlockedEither`).
3. It inserts `notifications` rows with `ON CONFLICT DO NOTHING`, status `pending`.
4. After commit it sends each pending row to APNs with `apns-collapse-id` set to the row id, then marks it `sent` or `failed`. The consumer's `event_deliveries` row is marked done only after every row is `sent` or `failed`. `APNSUnavailable` fails the delivery, so the bus retries it.
5. A redelivered event finds the rows already there and only sends the ones still `pending`. If a crash lands between the APNs call and the status update, the resend carries the same collapse id, so the phone shows one push.

## Which event sends which push

- **Proposal opened.** `proposal.created` goes to the cabal's other voters.
- **Vote closing.** Flow 33, below.
- **Trade done.** `trade.confirmed` and `trade.failed` go to the cabal's members. Under a switch (NOT4).
- **Money.** `deposit.credited`, `cashout.completed` and `cashout.partial` (for the landed part) go to the person paid (NOT1). Wind-down payouts after a ban (flow 29) are cash-outs and send the same events. Notify listens only to landed events from funding and treasury, so nobody is told they were paid before the money is there.
- **Replies and mentions.** `comment.created` goes to the parent's author and to each mentioned person. `chat.message_posted` goes to the mentioned people and, for a thread reply, to the parent's author.

## Flows

### 24 Push notifications

- **Commands.** `POST /v1/devices` runs `RegisterDevice`. `DELETE /v1/devices/{token}` runs `RemoveDevice`. Both write through `identity/contract.Devices`. `ops:SendTestPush` (in `monacoctl`) runs `SendTestPush`. `consumer:notify.test_requested` runs `Notify`.
- **Rules.** Register upserts on the token, so a phone that changes hands moves to the new user (`InvalidInput` for a bad token). Remove is idempotent. APNs answers of "bad token" or "unregistered" delete the row. APNs down or rejecting our key is `APNSUnavailable` or `APNSAuthFailed`, and the row stays `pending` for the next delivery.
- **Emits.** `notify.test_requested`, `notification.sent`. No consumer outside notify.
- **Writes.** `device_tokens` (through identity), `notifications`, `events`.
- **Money.** None moves. The money push follows the landed-money rule above.

### 32 Notification preferences

- **Command.** `PUT /v1/me/notification-preferences` runs `SetNotificationPreferences`. The body is five booleans, one per kind.
- **Rules.** Unknown keys are `InvalidInput`. Rate limited (`RateLimited`). The read is a plain `GET` with no flow.
- **Emits.** None.
- **Writes.** `users.push_off` through identity.
- **Money.** None.

### 33 Vote reminders

- **Command.** `poller:notify.vote_reminders` runs `RemindVoters`, every minute.
- **Rules.** For each open proposal with one hour or less left, push `vote_closing` to each voter whose ballot is uncast (`governance/contract.Proposals.UncastVoters`). A window under four hours uses its last quarter instead. The source id is derived from the proposal id, so each voter gets one reminder per proposal however often the poller runs.
- **Emits.** `notification.sent`.
- **Writes.** `notifications`, `events`.
- **Money.** None.

## Consumers

- **`notify`.** The event to push mapping above.
- **`notify.disable_devices_user_deleted`.** Deletes the person's `device_tokens` on `user.deleted`, through `identity/contract.Devices.DeleteFor`.

## Contract

- **Events.** `notify.test_requested`, `notification.sent`.
- **Imports.** Platform (including `platform/apns`), `identity/contract`, `cabal/contract`, `governance/contract`, `social/contract`, `trading/contract`, `funding/contract`, `treasury/contract`.
