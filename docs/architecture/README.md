# Backend architecture: the module map

Written 2027-01-01 for the `mvp` rebuild. Every later piece (scaffold, schema, CI selector) follows this page. Product decisions come from `docs/plans/mvp-decisions.md`, flows from `packages/flows/`, tables from `docs/plans/db-collapse.md` (the 28-table target).

| Doc | Covers |
| --- | --- |
| [platform.md](platform.md) | Outbox, NATS bus, consumer dedupe, idempotency keys, relayer, pollers, faultpoints, custom lint |
| [ledger.md](ledger.md) | The one double-entry ledger, `money_ops`, `chain_txs`, the pot lock, share math |
| [funding.md](funding.md) | Wallets, deposits, card onramp, bounces, withdrawals (flows 05, 06, 08, 15) |
| [treasury.md](treasury.md) | Funding a pot, cash-out, refunds, wind-down (flows 07, 14, 40) |
| [trading.md](trading.md) | Executing, retrying and force-resolving trades (flows 11, 12, 48) |
| identity, cabal, governance, social, notify, ranking, market, ops | Written by the sibling piece `mvp-arch-social` |

## Thirteen modules, one of them shared

**The backend is one Go binary with twelve modules and one shared `platform` layer.** The cut is the list from the handoff, with one change: `ledger` is its own module because three modules move money and all of them must write the same book.

| Module | Owns | Flows (registry `module` column) |
| --- | --- | --- |
| `platform` | Shared packages, not a module: database, outbox, bus, idempotency, chain clients, relayer, faultpoints, lint | none (flow 27 uses its dead-letter state) |
| `identity` | Users, handles, profiles, sign-in, account ban and delete | 01, 01a, 01e, 23, 23a, 47 |
| `cabal` | Cabals, members, invites, join codes, pause, ban | 02, 03, 04, 26, 29, 41, 42 |
| `governance` | Proposals, ballots, vote close | 09, 10, 13, 13a |
| `funding` | Wallets and the chain edge: deposits, onramp, bounces, withdrawals, SOL top-ups | 05, 06, 08, 15 |
| `treasury` | Pot membership money: fund, cash-out, refund, wind-down, activity reads | 07, 14, 40 |
| `trading` | Swaps through Jupiter, retry, force-resolve | 11, 12, 48 |
| `ledger` | The book: `money_ops`, `chain_txs`, ledger entries, balances, the pot lock | none: a store the three money modules call |
| `social` | Feed, comments, reactions, chat, follows, mutes, blocks, reports | 20, 20a, 21, 21b, 22, 44, 45, 46 |
| `notify` | Devices, push, preferences, reminders | 24, 32, 33 |
| `ranking` | Pot valuation and the leaderboard view | 19, 43 |
| `market` | Asset catalog, prices, history | 18, 49, 50 |
| `ops` | Operator audit, settings, app config, dead-letter commands, PostHog export | 27, 39 (registry says `admin`, `app`, `analytics`) |

- **Why `ledger` is separate.** Funding posts deposits and withdrawals, treasury posts funds and cash-outs, trading posts swap fills. Each posting must commit in the same transaction as the status change that causes it. If treasury owned the book, funding and trading would import treasury. A leaf `ledger` module that no other module's internals reach into keeps those edges narrow, and it is the single owner of the 5 money tables.
- **Why `ops` and not `admin`, `app`, `analytics`.** They are three small operator-facing pieces with no shared state with the product modules. The flow registry still names them `admin`, `app` and `analytics`, and `check.py` has no `ops`, `ledger` or `platform` value. Renaming that column is a follow-up for the owner of `packages/flows`.
- **Cut from the old tree.** The agent-process layer (`cmd/monacoctl/agents`, `api/spec/agents.yaml`, `cmd/gen/agents.go`), `referrals`, `system` (OPS4), the EVM and `multichain.Router` code (D4, TRA1), pre-IPO issuers (D3).

## Package layout per module

**Each module has five packages and one wiring file. Only `contract` is visible to other modules.**

```
internal/modules/<m>/
  module.go        package <m>: builds the module from its dependencies, registers routes, consumers, pollers
  contract/        public: event payload types and names, error codes, in-process interfaces and their value types
  domain/          pure rules and types: no I/O, no database, no clock reads
  app/             command and query handlers; declares the interfaces it needs from its adapters
  adapters/        HTTP handlers, sqlc stores, consumers, pollers, clients; implements app's interfaces
  sqlc/            generated from queries/<m>/*.sql; used only by adapters
```

- `contract` holds what crosses a module line and nothing else. An in-process interface there is implemented in the owning module's `adapters` and injected by `cmd/` through `module.go`.
- HTTP request and response types are generated from the API spec into the owning module's `adapters`. No module imports another module's HTTP types.
- Tests live beside the code. Flow tests (`flow07_test.go` and so on) live in the owning module's root package, so they may wire the real module.

## The import rule, in a form a script checks

**A module imports only `platform`, `errs`, `events`, and the `contract` package of the modules on its allow-list. It never imports another module's `domain`, `app`, `adapters`, `sqlc` or root. `testkit` imports no module.**

Package rules. `M` is the importing module. A path under `internal/` that matches no line on its row is forbidden. Standard library and third-party imports are governed by the lint analyzers in [platform.md](platform.md), not here.

```
# from                           may import
internal/errs                    (nothing under internal/)
internal/events                  internal/errs
internal/platform/**             internal/platform/**  internal/errs  internal/events
internal/testkit/**              internal/testkit/**  internal/platform/**  internal/errs  internal/events
internal/modules/M/sqlc          (nothing under internal/)
internal/modules/M/contract      internal/platform/money  internal/platform/ids  internal/platform/chain  internal/errs  internal/events
internal/modules/M/domain        internal/modules/M/contract  internal/platform/money  internal/platform/ids  internal/platform/chain  internal/errs
internal/modules/M/app           internal/modules/M/{domain,contract}  internal/modules/ALLOWED/contract  internal/platform/**  internal/errs  internal/events
internal/modules/M/adapters      internal/modules/M/{app,domain,contract,sqlc}  internal/modules/ALLOWED/contract  internal/platform/**  internal/errs  internal/events
internal/modules/M               internal/modules/M/**  internal/modules/ALLOWED/contract  internal/platform/**  internal/errs  internal/events
cmd/**                           anything
```

Module allow-list (`ALLOWED` above). A module may import the `contract` of the modules on its line and no other. Rows marked pending are drafts until `mvp-arch-social` confirms them.

```
# module       may import contract of
ledger         (none)
market         (none)                                   # pending mvp-arch-social
funding        ledger market
treasury       ledger market funding cabal trading
trading        ledger market funding cabal governance treasury
identity       ledger funding                           # pending mvp-arch-social
cabal          ledger market funding identity           # pending mvp-arch-social
governance     ledger market cabal trading              # pending mvp-arch-social
ranking        ledger market cabal social               # pending mvp-arch-social
social         identity cabal governance trading market # pending mvp-arch-social
notify         identity cabal governance trading treasury funding social  # pending mvp-arch-social
ops            (any contract)                           # pending mvp-arch-social
```

- Consuming an event means decoding its payload, so a consumer's module must list the emitter. `trading` consumes `proposal.passed` (governance) and `cashout.started` (treasury). `treasury` consumes `trade.confirmed` and `trade.failed` (trading) and `cabal.banned` (cabal).
- Two modules may list each other (`treasury` and `trading`). Go allows it because `contract` packages import no module, so no package cycle can form.
- `ledger` lists nothing. A money bug in a consumer module cannot reach into the book except through `ledger/contract`.

**What CI selects from this (for `ci-fast.md` step 7).** A change inside `M/{domain,app,adapters,sqlc}` or `M/module.go` tests `M` only. A change to `M/contract` tests `M` and every module whose line lists `M`. A change to `platform`, `errs`, `events` or `testkit` follows the shared-code rule in `ci-fast.md`. The lint that enforces the two blocks above reads them from this file, so the file and the check cannot drift.

## Shared packages and their rules

**Four shared packages. Each stays small, because a change to any of them widens every PR that touches it.**

- **`internal/platform/*`.** Infrastructure with no product rules: `db` (pool, unit of work, outbox, advisory locks), `bus` (NATS JetStream), `idem` (HTTP idempotency keys), `chain` (Solana, Jupiter, Privy clients and their interfaces), `relayer`, `money` (micros, units, `MulDiv`, `MulDivCeil`), `ids`, `clock`, `poller`, `faultpoint`, `httpx`, `observability`, `storage`, `lint`. Platform imports no module. Details in [platform.md](platform.md).
- **`internal/events`.** The envelope (`id`, `type`, `version`, `occurred_at`, `subject`, payload bytes), the registry interface and the codec. No payload types: each module keeps its own in `contract`, with golden files in `contract/testdata`. This moves the old per-event edits out of a shared package.
- **`internal/errs`.** The error type, `Wrap`, the `Code` type, the generic codes (`InvalidInput`, `Unauthorized`, `Forbidden`, `NotFound`, `RateLimited`, `Unavailable`, `Conflict`) and the HTTP mapping by class. A module declares its own codes (`InsufficientFunds`, `SwapNotRetryable`, ...) in `contract/errors.go`, each with one generic class.
- **`internal/testkit`.** Reused test databases, a fake clock, fakes for every `platform/chain` interface, an in-process bus, the faultpoint harness, and a helper that reads `packages/flows/backend/<id>.tsv` so a flow test asserts every listed outcome. It imports no module. Module fixtures live in the module.

## Table ownership: all 28 tables

**Each table has exactly one owning module: the only module whose code writes it. Other modules read it through the owner's `contract`, never by SQL.**

| Table | Owner | Note |
| --- | --- | --- |
| `users` | identity | pending mvp-arch-social. Holds `push_off`, `is_admin`, account status |
| `wallets` | funding | Person and pot wallets, plus the chain cursor. identity and cabal call `funding/contract.Wallets.Provision` |
| `device_tokens` | notify | pending mvp-arch-social. Only notify flows write it (24, and the delete-account consumer) |
| `user_blocks` | social | pending mvp-arch-social. Written only by flow 20a |
| `cabals` | cabal | pending mvp-arch-social. Status, pause and ban columns, `join_code` |
| `cabal_members` | cabal | pending mvp-arch-social. Member lifecycle, `last_seen_at` |
| `proposals` | governance | pending mvp-arch-social |
| `ballots` | governance | pending mvp-arch-social |
| `comments` | social | pending mvp-arch-social. Chat, proposal threads, feed replies |
| `reports` | social | pending mvp-arch-social |
| `feed_items` | social | pending mvp-arch-social |
| `reactions` | social | pending mvp-arch-social |
| `follows` | social | pending mvp-arch-social |
| `mutes` | social | pending mvp-arch-social |
| `money_ops` | ledger | Every money request and its status. [ledger.md](ledger.md) |
| `chain_txs` | ledger | Every signed outgoing transaction |
| `ledger_txns` | ledger | |
| `ledger_entries` | ledger | |
| `balances` | ledger | Running totals, rebuildable from entries |
| `relayer_sponsor_reservations` | platform | `platform/relayer` spending caps. [platform.md](platform.md) |
| `assets` | market | pending mvp-arch-social |
| `value_points` | market | pending mvp-arch-social. ranking appends pot points through `market/contract` |
| `notifications` | notify | pending mvp-arch-social |
| `events` | platform | Outbox |
| `event_deliveries` | platform | Consumer dedupe and dead letters |
| `idempotency_keys` | platform | |
| `admin_actions` | ops | pending mvp-arch-social. Written by the `admin.action` consumer |
| `ops_settings` | ops | pending mvp-arch-social. Global pause and reminder cursor, written through `ops/contract` |

- The leaderboard is a materialized view owned by ranking. It is not one of the 28.
- **Where this differs from DB3.** DB3 grouped `wallets`, `device_tokens` and `user_blocks` with identity when counting tables. Under the one-writer rule, `wallets` goes to funding (three modules wrote it in the old design: sign-in, create cabal, the deposit cursor), `device_tokens` to notify and `user_blocks` to social. The table count is unchanged.
