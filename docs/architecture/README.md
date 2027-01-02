# Backend architecture: the module map

Written 2027-01-01 for the `mvp` rebuild. Every later piece (scaffold, schema, CI selector) follows this page. Product decisions come from `docs/plans/mvp-decisions.md`, flows from `packages/flows/`, tables from `docs/plans/db-collapse.md` (the 28-table target).

| Doc | Covers |
| --- | --- |
| [platform.md](platform.md) | Outbox, NATS bus, consumer dedupe, idempotency keys, relayer, pollers, faultpoints, custom lint |
| [ledger.md](ledger.md) | The one double-entry ledger, `money_ops`, `chain_txs`, the pot lock, share math |
| [funding.md](funding.md) | Deposits, card onramp, bounces, withdrawals, SOL top-ups (flows 05, 06, 08, 15) |
| [treasury.md](treasury.md) | Funding a pot, cash-out, refunds, wind-down (flows 07, 14, 40) |
| [trading.md](trading.md) | Executing, retrying and force-resolving trades (flows 11, 12, 48) |
| identity, cabal, governance, social, notify, ranking, market, ops | `identity.md`, `cabal.md`, `governance.md`, `social.md`, `notify.md`, `ranking.md`, `market.md`, `ops.md`, written by the sibling piece `mvp-arch-social` (PR #8478) |

## Thirteen modules, one of them shared

**The backend is one Go binary with twelve modules and one shared `platform` layer.** The cut is the list from the handoff, with one change: `ledger` is its own module because three modules move money and all of them must write the same book.

| Module | Owns | Flows (registry `module` column) |
| --- | --- | --- |
| `platform` | Shared packages, not a module: database, outbox, bus, idempotency, chain clients, relayer, faultpoints, lint | none (flow 27 uses its dead-letter state) |
| `identity` | Users, handles, profiles, wallets, devices, blocks, sign-in, account ban and delete | 01, 01a, 01e, 23, 23a, 47 |
| `cabal` | Cabals, members, invites, join codes, pause, ban | 02, 03, 04, 26, 29, 41, 42 |
| `governance` | Proposals, ballots, vote close | 09, 10, 13, 13a |
| `funding` | The chain edge for people and pots: deposits, onramp, bounces, withdrawals, SOL top-ups, reconcile | 05, 06, 08, 15 |
| `treasury` | Pot membership money: fund, cash-out, refund, wind-down, activity reads | 07, 14, 40 |
| `trading` | Swaps through Jupiter, retry, force-resolve | 11, 12, 48 |
| `ledger` | The book: `money_ops`, `chain_txs`, ledger entries, balances, the pot lock | none: a store the three money modules call |
| `social` | Feed, comments, reactions, chat, follows, mutes, reports | 20, 20a, 21, 21b, 22, 44, 45, 46 |
| `notify` | Push, preferences, reminders | 24, 32, 33 |
| `ranking` | Pot valuation and the leaderboard view | 19, 43 |
| `market` | Asset catalog, prices, history | 18, 49, 50 |
| `ops` | Operator audit, settings, app config, dead-letter commands, PostHog export | 27, 39 (registry says `admin`, `app`; consumers `admin.audit`, `analytics`) |

- **Why `ledger` is separate.** Funding posts deposits and withdrawals, treasury posts funds and cash-outs, trading posts swap fills. Each posting must commit in the same transaction as the status change that causes it. If treasury owned the book, funding and trading would import treasury. A leaf `ledger` module that no other module's internals reach into keeps those edges narrow, and it is the single owner of the 5 money tables.
- **Why `ops` and not `admin`, `app`, `analytics`.** They are three small operator-facing pieces with no shared state with the product modules. The flow registry still names them `admin`, `app` and `analytics`, and `check.py` has no `ops`, `ledger` or `platform` value. Renaming that column is a follow-up for the owner of `packages/flows`.
- **Cut from the old tree.** The agent-process layer (`cmd/monacoctl/agents`, `api/spec/agents.yaml`, `cmd/gen/agents.go`), `referrals`, `system` (OPS4), the EVM and `multichain.Router` code (D4, TRA1), pre-IPO issuers (D3).

## Package layout per module

**Every module has the same layout. Only `contract/` is importable by other modules, and `contract/` imports only `platform/*`.** This is the layout of PR #8478 (mvp-arch-social), taken for every module so there is one.

```
apps/backend/internal/modules/<m>/
  module.go     wiring: routes, consumers, pollers, ops commands
  contract/     public: event payload types and names, error codes, in-process interfaces and their value types
  domain/       pure rules and types: no I/O, no database, no clock reads
  app/          commands, queries, consumers, pollers
  store/        SQL queries and sqlc output for the tables this module owns
  http/         route handlers, parse and validate at the boundary
```

- A `contract` interface is implemented in the owning module's `app` and injected by `cmd/` through `module.go`.
- Ops commands (`ops:<Command>` in the flow registry) are registered by the module that owns the flow, in its `module.go`. ops owns the audit, not the money commands.
- HTTP request and response types are generated from the API spec into the owning module's `http`. No module imports another module's HTTP types.
- Tests live beside the code and may import `internal/testkit`. Flow tests (`flow07_test.go` and so on) live in the module's root package, so they may wire the real module.

## The import rule, in a form a script checks

**A module imports only `platform` and the `contract` package of the modules on its allow-list. It never imports another module's `domain`, `app`, `store`, `http` or root. `testkit` imports no module.**

Package rules. `M` is the importing module. A path under `internal/` that matches no pattern on its row is forbidden. `_test.go` files may also import `internal/testkit/**`. Standard library and third-party imports are governed by the lint analyzers in [platform.md](platform.md), not here.

```
# from                           may import
internal/platform/errs           -
internal/platform/**             internal/platform/**
internal/testkit/**              internal/testkit/**  internal/platform/**
internal/modules/M/contract      internal/platform/**
internal/modules/M/domain        internal/modules/M/contract  internal/platform/money  internal/platform/ids  internal/platform/errs
internal/modules/M/store         internal/modules/M/domain  internal/modules/M/contract  internal/platform/**
internal/modules/M/app           internal/modules/M/domain  internal/modules/M/contract  internal/modules/M/store  internal/modules/ALLOWED/contract  internal/platform/**
internal/modules/M/http          internal/modules/M/app  internal/modules/M/domain  internal/modules/M/contract  internal/platform/**
internal/modules/M               internal/modules/M/**  internal/modules/ALLOWED/contract  internal/platform/**
cmd/**                           *
```

Module allow-list (`ALLOWED` above). A module may import the `contract` of the modules on its line and no other. Grammar: one module per line, then the allowed modules separated by spaces; `-` is none, `*` is every module; text after `#` is a comment. The social-side lines are #8478's, verbatim.

```
# module       may import contract of
ledger         -
market         -
identity       treasury ops
cabal          identity treasury market ops
governance     identity cabal market treasury trading ops
social         identity cabal governance trading market ops
notify         identity cabal governance social trading funding treasury
ranking        identity cabal market treasury ledger social
ops            identity
funding        ledger market identity cabal
treasury       ledger market identity funding cabal trading
trading        ledger market identity funding cabal governance treasury
```

- Consuming an event means decoding its payload, so a consumer's module must list the emitter. `trading` consumes `proposal.passed` (governance) and `cashout.started` (treasury). `treasury` consumes `trade.confirmed` and `trade.failed` (trading) and `cabal.banned` (cabal). `notify` consumes `deposit.credited` (funding) and `cashout.completed` (treasury).
- Modules may list each other (`treasury` and `trading`, `cabal` and `treasury`). Go allows it because `contract` packages import no module, so no package cycle can form.
- `ledger` lists nothing. A money bug elsewhere cannot reach into the book except through `ledger/contract`.
- ops lists only identity. Its `admin.audit` consumer decodes `events.AdminAction` from platform, and its `analytics` export forwards payloads as raw JSON, so neither needs another module's contract.

**What CI selects from this (for `ci-fast.md` step 7).** A change inside `M/{domain,app,store,http}` or `M/module.go` tests `M` only. A change to `M/contract` tests `M` and every module whose line lists `M`. A change to `platform` or `testkit` follows the shared-code rule in `ci-fast.md`. The lint that enforces the two blocks above reads them from this file, so the file and the check cannot drift.

## Shared packages and their rules

**Two shared trees, `internal/platform` and `internal/testkit`. Each stays small, because a change to either widens every PR that touches it.**

- **`internal/platform/*`.** Infrastructure with no product rules. Imports no module. Packages: `db` (pool, unit of work, outbox, advisory locks), `bus` (NATS JetStream, `Redrive`, `Discard`), `idem` (HTTP idempotency keys), `chain` (Solana RPC, the RPC webhook, Privy), `jupiter`, `coingecko`, `relayer`, `apns`, `realtime` (Ably), `auth` (Privy token check, admin flag), `storage` (photos), `money` (micros, units, `MulDiv`, `MulDivCeil`), `ids`, `clock`, `poller`, `faultpoint`, `httpx`, `observability`, `config`, `lint`, plus `errs` and `events` below. Details in [platform.md](platform.md).
- **`platform/events`.** The envelope (`id`, `type`, `version`, `occurred_at`, `subject`, payload bytes), the registry interface and the codec. No payload types: each module keeps its own in `contract`, with golden files in `contract/testdata`. This moves the old per-event edits out of a shared package. One exception: `events.AdminAction`, the audit payload of `admin.action`, because five modules emit it (cabal, identity, trading, treasury, ops) and only ops consumes it.
- **`platform/errs`.** The error type, `Wrap`, the `Code` type, the generic codes (`InvalidInput`, `Unauthorized`, `Forbidden`, `NotFound`, `RateLimited`, `Unavailable`, `Conflict`, `IdempotencyKeyReused`) and the HTTP mapping by class. Imports nothing under `internal/`. A module declares its own codes (`InsufficientFunds`, `SwapNotRetryable`, ...) in `contract/errors.go`, each with one generic class.
- **`internal/testkit`.** Reused test databases, a fake clock, fakes for every `platform/chain` and `platform/jupiter` interface, an in-process bus, the faultpoint harness, and a helper that reads `packages/flows/backend/<id>.tsv` so a flow test asserts every listed outcome. It imports no module. Module fixtures live in the module. Ledger's replay and invariant checks live in `ledger/contract/ledgertest` for the same reason.

## Table ownership: all 28 tables

**Each table has exactly one owning module: the only module whose code writes it. Other modules read it through the owner's `contract`, never by SQL.** The one read-only SQL exception is ranking's `leaderboard` materialized view over `value_points`, `ledger_entries` and `balances` (#8478).

| Table | Owner | Note |
| --- | --- | --- |
| `users` | identity | Holds `push_off`, `is_admin`, account status, tombstone |
| `wallets` | identity | Person and pot wallets. cabal attaches pot wallets through `identity/contract.Wallets.AttachPotWallet`; funding moves the chain cursors through `identity/contract.Wallets.AdvanceCursor` |
| `device_tokens` | identity | notify reads and deletes through `identity/contract.Devices` |
| `user_blocks` | identity | social reads through `identity/contract.Blocks` |
| `cabals` | cabal | Status, pause and ban columns, `join_code` |
| `cabal_members` | cabal | Member lifecycle, `last_seen_at` |
| `proposals` | governance | |
| `ballots` | governance | |
| `comments` | social | Chat, proposal threads, feed replies |
| `reports` | social | |
| `feed_items` | social | |
| `reactions` | social | |
| `follows` | social | |
| `mutes` | social | |
| `money_ops` | ledger | Every money request and its status. [ledger.md](ledger.md) |
| `chain_txs` | ledger | Every signed outgoing transaction |
| `ledger_txns` | ledger | |
| `ledger_entries` | ledger | |
| `balances` | ledger | Running totals, rebuildable from entries |
| `relayer_sponsor_reservations` | platform | `platform/relayer` spending caps. [platform.md](platform.md) |
| `assets` | market | |
| `value_points` | market | ranking appends pot points through `market/contract.History.Append` |
| `notifications` | notify | |
| `events` | platform | Outbox |
| `event_deliveries` | platform | Consumer dedupe and dead letters |
| `idempotency_keys` | platform | |
| `admin_actions` | ops | Written by the `admin.audit` consumer |
| `ops_settings` | ops | Global pause and reminder cursor, written through `ops/contract.Settings` |

- The leaderboard is a materialized view owned by ranking. It is not one of the 28.
- 19 tables from #8478 (identity 4, cabal 2, governance 2, social 6, notify 1, market 2, ops 2) plus 9 money and platform tables here (ledger 5, platform 4) make 28.
