# Monaco MVP cut plan

Goal: get Monaco down to the product loop in `docs/product.md` ("join, put money in, decide, watch the pot, decide again"), on Solana only. Everything outside that loop is deleted, along with the agent-process layer. This is not a rewrite. The money core stays: the outbox, idempotency, sign-save-broadcast, share math, and the crash tests.

Status: plan only. Nothing is cut until the operator says go. The decisions marked **D1–D6** need the operator's call before the PR that depends on them.

## 1. The MVP

| # | Feature | What the user does | Flows kept |
|---|---|---|---|
| 1 | Account | Signs in with a Privy OTP, picks a handle, sets a display name and photo, can delete the account | 00, 01, 01a, 01d, 01e, 23, 23a |
| 2 | Cabals | Creates a cabal with rules (join mode, voter set, threshold, expiry), joins by link or request, leaves | 02, 03, 04 |
| 3 | Money in | Deposits USDC to their Solana address. Card deposit depends on **D1** | 05, (06) |
| 4 | Fund | Moves USDC from the account balance into a pot and gets shares | 07, 08, 40 |
| 5 | Trade | Proposes a buy or sell of an xStock, votes, sees the trade execute; any member can retry a failed trade; the proposer can withdraw | 09, 10, 10a, 11, 12, 13, 13a |
| 6 | Pot | Sees the pot, holdings, stake, gain or loss, and price charts | 18, 19 |
| 7 | Money out | Cashes out part or all of a stake; withdraws USDC to a Solana address | 14, 15 |
| 8 | Leaderboard | One cabal board and one people board, depending on **D2** | 19a, 19b |
| 9 | Talk | Plain text chat per cabal, a comment thread per proposal, and block and report (App Store guideline 1.2 requires block and report on user content) | 20a, 21, 22 |
| 10 | Notify | Push for proposal opened, vote closing, trade done, money arrived; notification preferences | 10b, 24, 32, 33 |
| 11 | Ops | Pause or ban a cabal, dead letters, app config (force update) | 26, 27, 29, 39 |

**Out of the MVP:**
- multichain (Base, EVM, Robinhood Chain, Uniswap, bridges)
- pre-IPO tokens
- the global feed
- follows and the friends board
- referrals
- the share card
- the weekly ledger
- catch-up
- reorder cabals
- rule-change proposals
- Link X, link phone and nudges
- contact matching
- chat polls, attachments, moments, pins, reactions, GIFs and proposal messages

**Flows deleted:** 01b, 01c, 20, 21b, 21d, 22a, 22b, 22c, 22d, 22e, 22f, 25, 28, 30, 34, 35, 36, 37, 38. That's 19 of 58.

### Decisions for the operator

- **D1 Card deposit.** Recommendation: keep it (flow 06, `onramp_sessions`, `apps/web` fund page). Friends without crypto can't put money in otherwise, and the flow is already verified.
- **D2 Leaderboard.** Recommendation: keep right calls (19a, 19b), because product.md makes it the launch board. Drop the weekly ledger and the lead-change tables. The cheaper alternative is to rank by return and drop all six `call_board_*` tables, `calls` and `call_voters`.
- **D3 Pre-IPO.** Recommendation: cut it. product.md lists it as buyable, but it adds two issuers, 9-decimal units and fee rules on top of xStocks.
- **D4 Base deposit and withdraw.** Recommendation: cut them along with all of EVM. product.md offers Base for deposit and withdraw, but Solana only is the smaller, safer launch.
- **D5 Production data.** Do `staging` or production databases hold real user data in the cut tables? A drop migration deletes it for good. If yes, export before PR 4.
- **D6 Open PRs.** Recommendation:
  - **Land:** #6092 (Solana swap bytes checked against the approved trade) and #7639 (Cloudflare IP trust). Both are money or security fixes.
  - **Close:** #6093 (EVM, cut by D4); the process PRs #8462, #8374 and #8343; the UI-personality stack #6285 to #6290.
  - **Decide:** the F-launch drafts #6994, #6998 and #6999.

## 2. How to cut

The order is: freeze, slim the process, cut the features from the leaves inward, then slim the mobile code. Each PR leaves `staging` green and the core loop working.

**Dependency graph**

```
P0 freeze ── P1 baseline ──┬─ P2 process diet ─┬─ P3a referrals ─┐
                           │                   ├─ P3b share card ─┤
                           │                   ├─ P3c feed+follows┤
                           │                   ├─ P3d chat extras ┤
                           │                   ├─ P3e small flows ┤
                           │                   ├─ P3f pre-IPO (D3)┤
                           │                   └─ P3g multichain (D4) ── P4 drop tables (D5) ── P5 mobile cleanup ── P6 CI diet
```

- P3a to P3f are independent of each other and each branches from trunk.
- P3g goes last among the feature cuts, because it touches trading, funding and market, the money modules.
- P4 is one migration PR after every code cut. Code stops reading a table before the table is dropped.

**Every cut PR uses the same recipe** (build it once as `scripts/cut-feature.sh <flow-ids>`, a lever that prints every path below for the given flows; the deletions stay manual):
1. Delete `packages/flows/backend/<id>.tsv`, `packages/flows/app/<id>.tsv`, `internal/testkit/flows/f<id>.go` and `f<id>.gen.go`, and the `flow<id>_*_test.go` files.
2. Delete the module's commands, queries, consumers and adapters for the feature, and its `queries/<module>/*.sql`, then regenerate sqlc.
3. Delete the routes from `api/spec/<module>.yaml`, run `cmd/gen openapi`, and regenerate the Swift client.
4. Delete the event subjects and consumers from the bus config (`monacoctl bus apply` declares them).
5. Delete the mobile feature folder, its `mobile-core` sources and their tests.
6. Delete the docs sections and rerun `monacoctl docs flows`.
7. Check:
   - `just test backend`
   - `monacoctl flows check`
   - `just test mobile`
   - `just build mobile`
   - the core-loop journey (below)

**Core-loop journey (the live check for every PR):** run against the local backend on the worktree's simulator, funded from the QA pot. Sign in, create a cabal, deposit, fund $5, propose a buy of AAPLx, vote yes, see it execute, cash out $2, withdraw $1. It passes when every step shows its success state and the pot and balance numbers match the chain.

### P0 Freeze
- [ ] Resolve the 14 open PRs per D6.
- [ ] Delete the 400 MB of agent copies in `.claude/worktrees/` and the stale `.worktrees/` (`789-7`, `christele-land`, `m8-541`, `root-ln`) after checking each for unpushed work.
- Done when: `gh pr list` is empty or holds only kept PRs, and `git worktree list` shows only the primary checkout.

### P1 Baseline
- [ ] Run the core-loop journey on current `staging` and record what works and what breaks. This settles "what state is the app in".
- [ ] Record the numbers this plan should shrink:
  - 116 tables
  - 58 flows
  - about 92k lines of hand-written backend module code
  - about 72k lines of app Swift
  - about 48k lines of mobile-core
  - 17 workflows
  - 34k lines of scripts
  - 36k lines of docs
- Done when: a short note lists each journey step as pass or fail, with a screenshot.

### P2 Process diet
- **Keep:**
  - `internal/tools/gen` and `cmd/gen` (the generators)
  - `internal/tools/flows` and `monacoctl flows check`
  - `monacoctl ci affected`
  - `internal/testkit`
  - `scripts/agent-guard-dev-db.sh`
  - `scripts/githooks/check-staged-env.sh` and `check-staged-udid.sh`
  - the `monacoctl` ops commands: `relayer`, `qa`, `migrate`, `bus` and the swap recovery commands
- **Delete:**
  - `apps/backend/cmd/monacoctl/agents/` (93 files, about 35k lines), apart from a plain `agents check`, which becomes `just check`
  - `scripts/agent-guard.py` and its `rule_*` tests; push, force-push and merge protection move to GitHub branch rules
  - `docs/agents/rules.yaml` and `docs/agents/enforced.txt`, plus the generator that renders `AGENTS.md`
  - `.cursor/skills` copies of `.claude/skills`
  - `docs/legacy/` milestone plans
  - the `scripts/*_test.go` files that test removed scripts
- **Rewrite:** root `AGENTS.md` and `apps/backend/AGENTS.md` as one short page each: trunk `staging`, how to run, how to check, the money rules.
- **Allow comments again** in money code. Delete `scripts/agent-guard-go-comments.sh` and the `no_comments` SwiftLint rule. Comments say why, one line each.
- Done when: `just test backend` and `just test mobile` pass, CI is green, and a one-line app fix needs only branch, commit, PR, `just check`.

### P3a Referrals
Flows 25. Delete `internal/modules/referrals` (1.1k lines), `Features/Referrals`, `core/Referrals`, the handle-as-referral-link code, and the `apps/web` referral paths. Tables for P4: `referral_clicks`, `referrals`, `referral_codes`.

### P3b Share card
No flow. Delete `Features/ShareCard` (1.1k lines), `core/ShareCard` (1.3k) and any backend route that renders the card image.

### P3c Feed and follows
Flows 20, 21b, 21d, plus the feed parts of 21. Keep the comment thread on proposals: check that the 21 outcomes it needs survive, or split 21 first.
- Delete:
  - the feed in `internal/modules/social`: the files named `feed` (3k lines), follows, comment polls and comment reactions
  - `Features/Feed`, `Features/Friends`, `Features/Reactions`
  - `core/Feed`, `core/Social`'s follow code, `core/Reactions`, `core/Gifs`
- Tables for P4:
  - feed: `feed_cabals`, `feed_comments`, `feed_likes`, `feed_memberships`, `feed_mutes`, `feed_objects`, `feed_reactions`
  - follows: `follows`
  - comment extras: `comment_attachments`, `comment_poll_options`, `comment_poll_votes`, `comment_reactions`
  - contacts: `contact_matches`

### P3d Chat extras
Flows 22a to 22f. Keep send, read and delete of a text message, plus `chat_seen` for unread counts.
- Delete:
  - the chat polls, attachments, moments, pins, reactions and proposal messages in `social` (about 4k lines across the poll, attachment, moment, pin and reaction files)
  - the matching parts of `Features/Groups` (`GroupChatRowView.swift` at 604 lines shrinks with them) and `core/Chat`
- Collapse the five chat view layers into one screen and one row.
- Tables for P4: `chat_message_attachments`, `chat_message_reactions`, `chat_poll_options`, `chat_poll_votes`.

### P3e Small flows
Flows 01b (link phone), 01c (Link X), 28 (nudges), 34 and 35 (catch-up), 36 (reorder cabals), 37 (weekly ledger), 38 (rule-change proposals), 30 (planned multichain path, file only).
- Tables for P4:
  - `dev_x_links`, `catch_up_state`, `weekly_ledgers`, `weekly_ledger_skips`
  - `notification_broadcasts`, `notify_reminder_cursor` (check that flow 33 doesn't need it before dropping)
  - `call_board_lead_changes` (per D2)
- Delete `Features/Ledger`, the onboarding steps for phone and X, and the catch-up UI on Home.

### P3f Pre-IPO (D3)
Delete the Tessera and PreStocks listings, the units and fee rules, `market`'s pre-IPO and company-facts code (about 650 lines named so; grep `tessera|prestocks|pre_ipo|company_fact` for the rest), and the Pre-IPO copy in Markets. Tables for P4: `pre_ipo_profiles`, `pre_ipo_rounds`, `company_facts`, and `coingecko_usage` if nothing else uses CoinGecko.

### P3g Multichain (D4)
The largest cut and the riskiest, since it touches the money modules. Split it into two PRs: trading and market first, then funding and identity.
- Delete:
  - **trading:** `trading/app/route_exec*.go`, `swaplayer.go`'s EVM legs, and `trading/adapters/evm_*`
  - **market:** `market/adapters/uniswapquote`, and `market/app/router.go`'s cross-chain scoring
  - **funding:** `funding/app/evm_deposit_forward.go`, `resolve_evm_withdrawal.go` and `withdrawal_poller_evm.go`
  - **platform:** `platform/chain/multichain`, `platform/chain/evmsim` and `evm_address.go`
  - **mobile:** the EVM wallet in identity, the network picker in Deposit and Withdraw, and `LaunchFeatures`' chain list
- About 10k lines of non-test files are named for multichain (measured by filename), and more live inside shared files.
- Before deleting `trade_routes` and `trade_steps`, check whether the Solana-only path writes them. They have 53 and 7 query references, and the shared ones may be the swap record the Solana path uses too. If it does, keep them and drop only the EVM columns.
- Tables for P4:
  - `evm_deposit_forwards`, `evm_swap_locks`, `evm_simulation_account`
  - `treasury_evm_wallets`, `sell_bridge_fees`, `treasury_in_transit`
  - `trade_routes` and `trade_steps` only if the check above clears them
- Also check, and fix in this PR, the money risks the backend review raised:
  - trade balance checks without `LockCabal` (`execute_trade.go:337`)
  - concurrent withdraw replays both sign (`withdraw.go:108`)
  - that cash-out pays at the mark price, then sells, is intended
- Done when: the core-loop journey passes and `monacoctl verify all` passes for flows 07, 09, 11, 12, 14 and 15.

### P4 Drop tables (D5 first)
- One migration drops every table listed in P3, plus `price_backfills` and `admins`, which nothing reads.
- `just migrate db` locally, then `atlas` lint.
- Check that no query or Go file names a dropped table: rerun the table scan (`/private/tmp/claude-501/s/115261688832/scratchpad/flowaudit/` holds the scan script; copy it into `scripts/` if it earns a place).
- Expected: about 116 tables down to about 60 to 65. That's an estimate; it depends on D1 to D4.
- The staging deploy runs `predeploy`, which applies the migration. **Irreversible.** Pause for the operator before merging.

### P5 Mobile cleanup
- Finish the 11 files in `packages/mobile-core/legacy-baseline.tsv`. Delete `apps/mobile/Monaco/API/MonacoAPIClient.swift` (its one caller is `Features/Debug/DevBuyView.swift`) and the unused `Support/LiveRefresh.swift`.
- Move the samples, harnesses and previews (about 16k lines) out of shipping sources and into test support.
- Move `PrivyAuthService` onto `@Observable`.
- Replace the 5 `NotMigratedView` fallbacks, or delete what they guard.
- Either move code out of `MonacoCore` into the module targets, or delete the empty module targets. Recommendation: delete them. Thirteen modules is a split the app doesn't need yet.

### P6 CI diet
Cut `.github/workflows` from 17 files to 4: backend, mobile-core, iOS, nightly. Rewrite `docs/architecture/ci.md` as one page. Keep the affected-test selection and the flow check.

## 3. What stays unproven
- Whether the current `staging` runs the core loop end to end: P1 answers it.
- Whether `trade_routes` and `trade_steps` are Solana-path data: P3g answers it.
- The three money risks: a reviewer read them in the code; nobody has reproduced them.
- The final table count and line counts: estimates until P4.
