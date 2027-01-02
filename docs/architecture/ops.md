# Ops

**Ops owns the operator's tools and the app's config: `admin_actions` and `ops_settings`.** It ships as `monacoctl` commands plus admin routes under `/v1/admin`. The admin web app comes after launch (OPS2). There is one operator, signed in with Privy and marked `users.is_admin`, and every action is audited (OPS1). Module shape and import rules are in [identity.md](identity.md#every-module-has-the-same-shape).

The flow files name this module `admin` (flow 27) and `app` (flow 39). Both are `modules/ops`: one package tree, one owner of these two tables.

## Tables

- **`admin_actions`.** One row per operator action: actor, `action` enum, `target_type` enum, `target_id`, `reason`, `before` and `after` as JSON, time. Bans, pauses, swap fixes, refunds and dead-letter decisions all land here. The source event id is unique, so a replayed `admin.action` writes one row.
- **`ops_settings`.** `(name PK, value jsonb, updated_at, updated_by)`. Keys: `global_pause` (written by cabal through `contract.Settings`) and `app_config` (the minimum iOS build).

## Who may act

- **Admin routes.** `platform/auth` verifies the Privy token. Then `users.is_admin`, read from `identity/contract.Users`, must be true, or the route is `AdminForbidden`. No service tokens and no approval step (OPS1 drops `admin_approvals`).
- **`monacoctl`.** Runs on the operator's machine or a one-off job against the same API and database roles. Commands that change data call the owning module's `contract`, never its tables, and record an `admin.action` with the operator and a reason.
- **No agent layer.** The rebuild cuts the agent-process layer. An agent doing QA uses `monacoctl` like a person.

## Flows

### 27 Dead letters

- **Commands.** `poller:admin.deadletters` runs `RecordDeadLetter`. `POST /v1/admin/dead-letters/{id}/redrive` runs `RedriveDeadLetter`. `POST /v1/admin/dead-letters/{id}/discard` runs `DiscardDeadLetter`.
- **What a dead letter is.** An `event_deliveries` row in status `dead` with its `error`, after a consumer failed its last retry. The platform owns `event_deliveries`. Ops changes it only through the platform outbox API, `platform/bus.Redrive(delivery)` and `platform/bus.Discard(delivery)`.
- **Record.** The poller reads new `dead` rows, logs each with its consumer, event id and error as fields, and alerts. It writes nothing.
- **Redrive.** Needs a reason (`ReasonRequired`). Only a `dead` row can be redriven (`DeadLetterNotOpen`; `NotFound` for an unknown id). Resets the row to pending and republishes the event. The consumer dedupes on the event id, so a redrive never applies a handler's effect twice.
- **Discard.** Same checks. Marks the row discarded and keeps it.
- **Emits.** `admin.action`, written in the same transaction as the delivery change. Consumed by `admin.audit`.
- **Writes.** `event_deliveries` (through `platform/bus`), `events`; `admin_actions` through the consumer.
- **Money.** A dead money consumer (a credit, a payout) is fixed by a redrive, which reruns the idempotent handler. It is never fixed by writing ledger rows by hand. Discarding a money delivery needs the reason to say how the money was settled.

### 39 App config

- **Query.** `GET /v1/app/config` runs `GetConfig`. No sign-in needed.
- **Rules.** Returns `min_ios_build` from `ops_settings['app_config']`. The app compares its build number and shows `UpdateRequired` when it is below the minimum. Set with `monacoctl app set-min-build <n>`, which writes `admin.action`.
- **Emits.** None.
- **Writes.** None.
- **Money.** None.

## Consumers

- **`admin.audit`.** On `admin.action`, inserts one `admin_actions` row, unique on the event id. It decodes `platform/events.AdminAction`, the one shared payload type, which every module that takes an operator action emits. One place writes the audit log.
- **`analytics`.** The PostHog server export (OPS3). Subscribes to every event the flow files route to `analytics`. It reads the `platform/events` envelope and decodes each payload as raw JSON, keeps only allow-listed keys (ids, kinds, statuses, times), and drops the rest, so handles, names and addresses never leave. Idempotent on the event id through PostHog's `uuid`.

## `monacoctl` commands

Flows with an `ops:` trigger are documented in the owning module's page.

- **Money.** `RefundFundTransfer` (treasury, TRE3), `ForceResolveSwap` (trading, flow 48). Owned by the money modules.
- **Market and push.** `BackfillPrices` (flow 50), `SendTestPush` (flow 24).
- **People.** Dev-user pool: create and delete dev users for agent QA (IDE3, identity). `admin grant <handle>` and `admin revoke <handle>` set `users.is_admin` through `identity/contract.Users.SetAdmin`.
- **Platform.** `migrate`. The worker creates the NATS stream and consumers when it starts.

## Contract

- **Events.** `admin.action`, payload `platform/events.AdminAction` (actor, action, target type and id, reason, before, after).
- **`Settings`.** `Get(name)`, `Set(name, value, actor)`, for `global_pause` and `app_config`.
- **Imports.** Platform, `identity/contract`. `analytics` decodes payloads as raw JSON, so it imports no other module's contract.
