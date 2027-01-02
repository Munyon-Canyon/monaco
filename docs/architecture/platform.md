# Platform: outbox, bus, idempotency, relayer, faultpoints, lint

**`internal/platform` is the shared infrastructure every module uses. It holds no product rule and imports no module.** It owns 4 of the 28 tables: `events`, `event_deliveries`, `idempotency_keys`, `relayer_sponsor_reservations`. Decisions: PLA1 (keep NATS JetStream), PLA2 (keep the relayer: co-sign plus top-ups), PLA3 (keep the custom lint and faultpoints).

No flow in `packages/flows` has module `platform`. Flow 27 (dead letters, owned by ops) acts on the dead state defined here.

## Packages

| Package | Job |
| --- | --- |
| `db` | Pool, `UnitOfWork.Do(ctx, func(tx) error)`, outbox writer, advisory locks, test template database hook |
| `bus` | NATS JetStream: relay, consumer runtime, dedupe, dead state, redrive |
| `idem` | HTTP `Idempotency-Key` middleware and its store |
| `chain` | Interfaces and clients for Solana RPC, the RPC webhook, Privy. Fakes live in `testkit` |
| `jupiter`, `coingecko` | Jupiter quote and swap client (market and trading), CoinGecko backfill client (market, MAR1) |
| `errs`, `events` | The error type and generic codes; the event envelope, registry and codec ([README.md](README.md)) |
| `auth`, `realtime`, `apns` | Privy token check and admin flag; Ably tokens and publish (SOC3); Apple push |
| `relayer` | Fee-payer co-signing and sponsor caps |
| `money` | `Micros`, `Units`, `Signed`, `MulDiv` (floor), `MulDivCeil`. No floats |
| `ids`, `clock` | Typed ids parsed from database values, and the only clock |
| `poller` | Ticker framework with one leader per poller |
| `faultpoint` | Named crash points, compiled in only under the `faultpoints` build tag |
| `httpx`, `observability`, `storage` | Router and error mapping, logs, metrics, traces, object storage for photos |
| `lint` | The custom analyzers (PLA3) |

## Outbox: the event is written in the same transaction as the change

**A module never publishes to NATS directly. It inserts a row into `events` inside the transaction that made the change, so the event exists if and only if the change committed.**

- `events`: `id` (uuid, database default), `type` (text), `version` (int), `subject` (text, the aggregate id, for example a cabal id), `payload` (jsonb), `occurred_at`, `published_at` NULL, `actor_kind`, `actor_id`. The `agent` actor kind is cut.
- `db.Tx.Emit(ctx, events.Event)` is the only writer. It returns the database-generated id, which is the first half of the NATS message id below.
- The payload type and its name live in the emitting module's `contract`. `platform/events` has the envelope, the registry interface and the codec only, plus the shared `AdminAction` payload.
- The relay (`bus.Relay`) is one poller. It reads unpublished rows in order, 100 at a time, publishes each to JetStream with header `Nats-Msg-Id = <events.id>.<xmin>`, and sets `published_at` after the publish acks. It holds no transaction while it publishes. `xmin` is the row's Postgres version: the update to `published_at` applies only if the row is still the version that was sent, so a redrive that lands in between is not lost. A crash between publish and update republishes the same message id; JetStream drops it inside the dedupe window (10 minutes), and consumer dedupe drops it after.
- `published_at` means "JetStream has it", not "every consumer handled it". For that, read the consumer's pending count.
- Events are kept 30 days after `published_at`, then deleted by a sweep. The sweep skips any event with a `dead` delivery, so a dead event can always be redriven. Nothing reads old events for money: balances come from the ledger.
- **Every money step driven by an event also has a sweeper.** A consumer is the fast path; a poller keyed on `money_ops` status is the backstop, so a dead delivery delays a money step but never strands it. Each money module doc names the sweeper for each step.

## The bus: one durable consumer per handler, at-least-once, deduped in the handler's transaction

**Every consumer runs at least once per event and commits its effect at most once.** NATS JetStream is kept (PLA1).

- One stream, `EVENTS`, for every module. Subject: `monaco.events.<type>`, for example `monaco.events.trade.confirmed`. Messages are kept 7 days.
- One durable pull consumer per handler, named `<module>.<consumer>` exactly as in the flow registry's `consumers` column (for example `treasury.cashout`, `trading.cashout_sell`). NATS does not allow dots in a durable name, so there the dots become dashes (`treasury-cashout`). A module registers its handlers in `module.go`.
- The worker that leads creates the stream and every durable before it starts the relay. A standby worker changes nothing in NATS, so an old version waiting to lead cannot undo a new consumer's events. A new consumer receives only events published after it was created.
- Only the worker connects to NATS (`NATS_URL`). The API writes to the outbox and needs no connection.
- **`bus.InTx`** runs the handler inside `UnitOfWork.Do`. The first statement inserts `event_deliveries(consumer, event_id)`. A conflict means the handler already committed: the runtime acks and skips. The handler's writes, its own outbox events and the delivery row commit together. The message is acked after commit. A crash before the ack only causes a redelivery that the delivery row absorbs.
- **`bus.HandlerFirst`** is for a handler that calls an outside service or opens its own transactions. It skips an event that already has a delivery row, runs the handler, then writes the row. A crash between the two runs the handler again, so the handler itself must be safe to run twice.
- A handler has 60 seconds. JetStream redelivers an event that was not acked within 90 seconds, which is how long a crashed worker delays the events it held. A worker that is stopped cleanly hands its event back at once.
- **No ordering guarantee.** A consumer must not assume `trade.submitted` arrives before `trade.confirmed`. Handlers use guarded status moves (`WHERE status = $from`) and treat a lost race as done.
- **Retries and the dead state.** A handler error is classed by `errs`: retryable codes are redelivered with backoff, 8 attempts in all, from 1 second and tripling. The runtime counts the attempts from the message; JetStream's own limit stays off, because it would drop an event without recording it. After the last attempt, or at once for a non-retryable code, the runtime writes `event_deliveries` with `status = 'dead'`, `error`, `attempts`, `dead_at`, then acks. `event_deliveries` columns: `consumer`, `event_id`, `status` (`done`, `dead`, `discarded`), `attempts`, `error`, `created_at`, `dead_at`. Primary key `(consumer, event_id)`.
- **Redrive (flow 27).** `bus.Redrive(consumer, event_id)` deletes the dead row and clears `published_at`, so the relay publishes the event again. Consumers that already handled it skip it by their delivery row. `bus.Discard(consumer, event_id)` sets `discarded`. The ops module owns the commands and the audit; `bus` owns the mechanics. Money handlers are safe to redrive because they are keyed (below).
- Handlers never start goroutines (lint `no-go-in-modules`). Each consumer handles one event at a time.

## Idempotency: two layers with two lifetimes

**`idempotency_keys` stores the reply to a retried HTTP request for 24 hours. `money_ops.request_key` (ledger) binds a request to one money operation forever.** A money request needs both: the first gives the client the same reply, the second makes a replay after the sweep find the first operation instead of paying twice.

- Every `POST` that changes state requires the `Idempotency-Key` header (a client uuid). The `idem` middleware hashes method, route, user and body.
- `idempotency_keys`: `user_id`, `key`, `request_hash`, `status` enum (`claimed`, `completed`), `claimed_until`, `response_status`, `response_body`, `created_at`. Primary key `(user_id, key)`.
- **Claim.** Insert `claimed` with `claimed_until = now + 30 s`, in its own short transaction. If the row exists: same hash and `completed` returns the stored reply; same hash and `claimed` and not past `claimed_until` returns `409 RequestInProgress`; past `claimed_until` is taken over with a guarded update on `claimed_until`; a different hash returns `422 IdempotencyKeyReused`.
- **Complete.** The handler runs, then a guarded update stores the reply. A 5xx reply deletes the claim so the client can retry.
- The sweep deletes rows older than 24 hours.
- A money handler passes the same key into its `request_key` (`fund:<user_id>:<key>` and so on, see [ledger.md](ledger.md)), so a takeover after a crash resumes the same `money_ops` row.

## Relayer: the platform pays the fee, within caps

**The relayer wallet is the fee payer on every transaction Monaco signs. Privy signs the user or pot side, the relayer co-signs as fee payer.** PLA2 keeps what exists: co-sign plus SOL top-ups.

- `relayer.CoSign(ctx, tx, SponsorRequest)` checks the transaction's fee payer is the relayer, that the relayer key signs nothing but the fee-payer slot, and that no instruction moves the relayer's own SOL except the fee and top-up transfers the relayer built.
- **Sponsor caps.** Before co-signing, `relayer.Reserve` takes an advisory lock per scope and checks three rolling 24-hour budgets in lamports: per user, per destination address, global. It inserts one `relayer_sponsor_reservations` row per scope (`ref` = the `chain_txs` id, `scope`, `scope_key`, `lamports`, `created_at`, `released_at`). Over any budget returns `RateLimited` (`sponsor_budget`). An expired or failed chain transaction releases its reservation.
- **Rent and top-ups.** A person's or pot's wallet needs SOL only for token account rent. The top-up job lives in funding (it knows which wallets exist). When a wallet is below 0.002 SOL before a send, funding builds a top-up to 0.004 SOL, signed by the relayer alone, and records it as `chain_txs kind = 'topup'` through the same sign-save-broadcast cycle. It refuses when the relayer's own balance would fall below its floor, and alerts.
- The relayer key is loaded once at start from the secret store. No module reads it.

## Pollers and webhooks

- `poller.Run(name, every, fn)` takes `pg_try_advisory_lock(hash(name))` on a dedicated connection, so one replica runs each poller. Pollers are named `<module>.<name>` as in the flow registry (`funding.deposit_watch`, `funding.treasury_reconcile`).
- Each poller tick is one or more short transactions. It never holds a transaction across a chain call.
- The RPC webhook (FUN3) is an HTTP route in funding. It checks the provider signature with a constant-time compare, then emits `wallet.balance_rose` and does nothing else. The backstop poller covers a missed webhook.

## Faultpoints and the crash-test harness

**A faultpoint is a named place where a test kills the process. Every `crash:<point>` outcome in `packages/flows/backend/*.tsv` is a faultpoint, and each flow test proves the flow recovers from it.** PLA3 keeps them.

| Point | Where it sits |
| --- | --- |
| `after-create` | A `money_ops` row committed, nothing signed yet |
| `after-sign` | Signed bytes exist in memory, not yet saved to `chain_txs` |
| `after-broadcast` | Saved bytes sent, status change not yet committed |
| `after-execute` | A swap landed on chain, the landing not yet recorded |
| `before-commit` | Inside the transaction, just before commit |
| `after-publish` | Relay published to NATS, `published_at` not yet set |
| `after-sell-request` | A cash-out sell swap opened, its parent not yet updated |
| `after-sell-confirm` | A sell landed and credited `cashout`, the parent not yet advanced |

- `faultpoint.Hit(ctx, name)` is a no-op in normal builds (`hit_off.go`). Under `-tags faultpoints` it reads the armed point from the context and returns `faultpoint.Crash`, which the harness turns into a process abort at that point.
- The harness (`testkit/crash`) runs a flow with one point armed, drops every in-memory object, rebuilds the module on the same database and fake chain, runs its pollers and consumers until quiet, then asserts: the flow's final state is one of its listed outcomes, the ledger `Replay` and `Invariants` pass, and the fake chain saw no signature twice.
- Crash tests run in the full suite on each push to `mvp`, not in the one-module PR job (`ci-fast.md`).

## Tests and the database

**Call `testkit.DB(t)` for an empty database with the full schema. Use `testkit.FreshDB(t)` only when the test needs its own copy.**

- `DB` takes a database from a pool that the test process reuses. After the test, it deletes every row, restarts sequences and refreshes the leaderboard.
- `DB` connects as `testkit_app`, a role that cannot change the schema or switch triggers off. The append-only ledger rules therefore hold in tests.
- `FreshDB` clones the template, connects as the owner, and drops the clone afterwards. Use it for a test that changes the schema or needs exact sequence values.
- Call `t.Parallel()` before `DB`. A paused test that already holds a database makes the pool grow.
- Close rows and transactions before the test ends. A connection still in use after 5 seconds fails the test.
- Set `MONACO_TEST_DATABASE_URL` to a Postgres 16 superuser. The default is `postgres:postgres@localhost:54323/postgres`. Set `max_connections` to 500 or more when many packages run at once.
- A process that needs more databases than `GOMAXPROCS` prints a warning and never fails for it. `go test` hides the output of passing packages, so read the warning with `-v` or `-json`.

## Custom lint (PLA3)

**One `nogo`-style analyzer binary runs in the PR job. Each analyzer exists because a reviewer kept catching the same thing.**

| Analyzer | Fails when |
| --- | --- |
| `imports` | An import breaks the package rules or the module allow-list in [README.md](README.md). It parses the two fenced blocks under "The import rule", so the doc is the config |
| `wallclock` | `time.Now`, `time.Since`, `time.After` or `time.Sleep` outside `platform/clock` |
| `float-in-money` | A `float32` or `float64` in any `domain` package, in `platform/money`, or in a struct field named like an amount |
| `no-go-in-modules` | A `go` statement or `errgroup` under `internal/modules` |
| `no-getenv` | `os.Getenv` or `os.LookupEnv` outside `cmd/` and `platform/config` |
| `no-http-in-app` | `net/http` imported by a `domain` or `app` package |
| `no-new-ids` | `uuid.New` or `uuid.NewString` under `internal/modules`: ids come from the database |
| `uow-only` | `pgx` `Begin` outside `platform/db`, or a chain client call inside a `UnitOfWork.Do` body |
| `no-comments` | A comment in Go code outside the allowed forms (PROC1) |
| `faultpoints` | A `crash:<point>` in a flow file names no `faultpoint` constant, or a constant is hit by no flow |

- Each analyzer has an allow file only where a real exception exists, listed by file, with the reason.
- The analyzers and their golden tests live in `platform/lint`. A change there runs only the lint tests and the lint over the tree.
