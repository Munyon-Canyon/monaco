# MVP rebuild: handoff

Branch `mvp` is an empty-tree rebuild of Monaco. It shares no history with `staging`. Read this page first, then `mvp-decisions.md`.

## Where it stands (2027-01-01)

- **Done, step 1: flows.** `packages/flows/` holds 45 MVP flows, one backend and one app TSV each, a README table, and `check.py`. Run `python3 packages/flows/check.py`.
- **Done: every product decision.** `mvp-decisions.md`, one line per decision.
- **Done: commit hooks.** `scripts/githooks/`: staged `.env` secret check, simulator-UDID check (one-pass grep), staged Go and Swift lint. Install with `ln -s ../../scripts/githooks/pre-commit .git/hooks/pre-commit`, or set `core.hooksPath`.
- **Planned, not built:** architecture, DB, CI. Plans are in this folder.

## The steps, in order

1. **Secure GitHub before anything pushes.** The `lognorman20` login was stolen (credential stealer, public "wfx-loot" campaign) and was used again on 2026-12-30. Change the password, reset 2FA, revoke sessions, tokens, OAuth apps and keys, then rotate every Actions secret. Turn on branch rules for `main` and `staging`. Do this from a trusted device.
2. **Architecture per core system.** For each system, write how it works on `mvp`: module boundaries, commands, events, consumers, money rules. Keep module imports narrow so "tests of the changed module" is close to "tests of everything affected" (see CI below). Sources: `mvp-cut.md`, the old `apps/backend/internal/modules` on `staging` (read, do not copy slop).
   - Systems: identity, cabal, funding, treasury, market, governance, trading, ranking, social (chat, comments, feed, follows), notify, ops, platform (outbox, events, idempotency, relayer).
3. **DB models.** Build the 28-table target in `db-collapse.md` ("Target: 24 tables" plus "Feed and follows are back"). Postgres enums for every kind and status column. One ledger, one `money_ops`, one `chain_txs`. Rebuild the money property tests, ledger replay and crash-point tests with it; the money code is a rewrite, not a port.
4. **Backend code**, flow by flow, against `packages/flows`.
5. **CI**, built with the first backend code, not before. Plan: `ci-fast.md` (target: backend-only PR under 1 min at p50) on top of `ci-cut.md`. Decided: CI1 to CI4 in `mvp-decisions.md`. A PR tests its changed module, the full run starts on each push to `mvp`, and slowness warns but never fails a PR. Do not port the old workflows.
6. **Design system:** owned by the design work on `logan/feat/design-system` and `logan/feat/new-layouts`. Not part of this handoff.

## Rules that carry over

- **No-comments rule stays** (Go and Swift).
- **Money:** every money operation safe to run twice; tell users they were paid only once money has landed; double-entry ledger; sign, save, then broadcast.
- **Ask before** merge to `main`, writing a production DB, deleting data.
- **Never copy** from `staging`'s `.github/` or from commits `abaf168c2` and `0c4d33f5d` ("ci: refresh build cache", "ci: restore"). They added and then removed a credential stealer in `.github/workflows/ci-warm.yml`.

## Open questions

- **Design tab follow-ups:** the new layouts rank by profit and loss (should be percent return with dollars beside it), show four push switches (should be five), and show votes as chat messages (flow 22e is cut).
- **Repo git config:** the shared `.git/config` on the old machine set author `t <t@example.com>`; check the new machine's identity before committing.

## Files here

- `mvp-decisions.md`: every decision and answer.
- `mvp-cut.md`: the original cut plan (its "out of MVP" list is outdated: feed and follows are kept).
- `db-collapse.md`: 116 tables to 28, with the reasons each merge was taken or rejected. `db-collapse-scripts/` replays the old migrations to count tables.
- `ci-cut.md`: where CI time went on `staging`, and the ranked cut list.
- `ci-fast.md` + `ci-fast-checklist.md`: the under-1-minute plan against the 59-item checklist.
