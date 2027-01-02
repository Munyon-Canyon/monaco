# DB collapse plan for the MVP rebuild

Written 2027-01-01. Read-only study of `apps/backend/migrations` (168 files), `queries/` and `internal/modules/`. Nothing was run against a database.

**The MVP schema goes from 116 tables to 62 after the decided cuts, and to 47 after the collapses below.** All three numbers are measured by scripts that replay the migrations, not guessed.

| Stage | Tables | What changed |
|---|---|---|
| Today | 116 | Final state after all 168 migrations |
| After MVP cuts | 62 | 54 tables dropped by `mvp-decisions.md` and `mvp-cut.md` |
| After collapses | 47 | 12 merges, which remove 15 more tables |

- Scripts: `/private/tmp/claude-501/s/115261688832/scratchpad/dbc/dump.py` (final columns per table) and `/private/tmp/claude-501/s/115261688832/scratchpad/dbc/count.py` (the counts). The scratchpad can be wiped. Copy them if you want to keep them.
- D2 (what ranks the board) is still open. The counts assume the proposed answer, "return only", which drops the 8 right-calls tables. If you keep right calls, see [If D2 keeps right calls](#if-d2-keeps-right-calls-the-count-is-51-not-47).

## The rules behind every verdict

**Merge tables that share a shape and a lifecycle. Keep tables apart when merging would lose a real foreign key, mix two money books, or mix two retention rules.**

- **No bare `target_id`.** Where a row can point at two parents, use one nullable column per parent, each with its own foreign key, plus a CHECK that exactly one is set. Postgres then still rejects a comment on a proposal that doesn't exist. A `target_kind` plus a bare `target_id` would lose that check.
- **Money tables stay double-entry and safe to rerun.** No merge touches the ledgers or removes a unique key that stops a credit or a payout from happening twice.
- **Enum columns over state tables.** When a table only records "this row is now in state X", it becomes a status or timestamp column on that row.

## Cuts already decided: 54 tables go

**These go because the feature is cut. No design question is left.** Measured group sizes:

| Tables | Why |
|---|---|
| `referral_clicks`, `referral_codes`, `referrals` (3) | Referrals cut (P3a) |
| `feed_cabals`, `feed_likes`, `feed_memberships`, `feed_mutes`, `feed_objects`, `feed_reactions`, `follows`, `contact_matches`, `asset_price_moves` (9) | Feed, follows and contacts cut (P3c). `asset_price_moves` only feeds the feed's price-move card (`social/adapters/feed_price_move.go`) |
| `comment_attachments`, `comment_poll_options`, `comment_poll_votes`, `comment_reactions` (4) | Comment extras cut (P3c) |
| `chat_message_attachments`, `chat_message_reactions`, `chat_poll_options`, `chat_poll_votes` (4) | Chat extras cut (P3d) |
| `dev_x_links`, `catch_up_state`, `weekly_ledgers`, `weekly_ledger_skips`, `notification_broadcasts`, `call_board_lead_changes` (6) | Small flows cut (P3e). `notification_broadcasts` is a second dedupe guard: `notifications` already has `UNIQUE (source_event_id, user_id, kind)` (`notify/app/push.go:363`) |
| `pre_ipo_profiles`, `pre_ipo_rounds`, `company_facts`, `coingecko_usage` (4) | D3 and MAR1 (one-time CoinGecko backfill, no monthly budget to count) |
| `evm_deposit_forwards`, `evm_swap_locks`, `evm_simulation_account`, `treasury_evm_wallets`, `sell_bridge_fees`, `treasury_in_transit`, `trade_routes`, `trade_steps` (8) | D4 and TRA1. `trade_steps` is EVM only: the Solana path is exactly the swaps with no step rows (`queries/trading/swaps.sql:65,74`) |
| `price_backfills`, `admins` (2) | Nothing reads them (P4) |
| `user_sessions`, `revoked_sessions` (2) | IDE2: rely on 1-hour Privy token expiry |
| `system_pings` (1) | OPS4 |
| `admin_approvals` (1) | OPS1: single operator plus audit |
| `cabal_activity` (1) | TRE2: derive from the ledger |
| `proposal_close_reminders` (1) | GOV2 |
| `calls`, `call_voters`, `cabal_calls`, `call_board_baselines`, `call_board_closed`, `call_board_entries`, `call_board_runs`, `call_board_triggers` (8) | D2 as proposed (return only). Still open |

Two of your examples disappear with the cuts: `revoked_sessions` needs no column at all under IDE2, and `call_board_closed` goes with the right-calls board.

## 1. Talk: one `comments` table replaces chat messages and proposal comments

**Collapse.** `cabal_messages` and `feed_comments` become one `comments` table. Today every proposal comment is written twice: once in `feed_comments`, and once as a copy in `cabal_messages` (`cabal_messages.comment_id` points back at it). The merge deletes that copy machinery.

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | |
| `cabal_id` | uuid NOT NULL FK `cabals` | Every thread lives in one cabal |
| `proposal_id` | uuid NULL FK `proposals` | NULL = the cabal chat. Set = that proposal's thread |
| `thread_kind` | enum `comment_thread` (`cabal_chat`, `proposal`) | CHECK `(thread_kind = 'proposal') = (proposal_id IS NOT NULL)`. This is your "target kind", backed by real foreign keys |
| `parent_id` | uuid NULL | One level of replies. FK `(cabal_id, parent_id)` to `comments (cabal_id, id)` keeps replies in the same cabal |
| `author_kind` | enum `comment_author` (`user`, `system`) | CHECK `(author_kind = 'user') = (author_id IS NOT NULL)` |
| `author_id` | uuid NULL FK `users` | |
| `system_outcome` | enum (`trade_confirmed`, `trade_failed`, `proposal_failed`, `proposal_expired`) NULL | SOC2 system replies. Unique on `(proposal_id, system_outcome)` where `author_kind = 'system'`, so a rerun writes nothing |
| `reply_to_user_id` | uuid NULL | For the reply and mention pushes (NOT3) |
| `body` | text NULL, CHECK 1 to 2000 chars | Chat allowed 2000 and comments 1000 today. Pick one limit |
| `reply_count`, `last_reply_at` | int, timestamptz | Counters on the parent row, as chat has them now |
| `created_at`, `deleted_at` | timestamptz | |
| `deleted_by`, `deleted_by_kind` | uuid, enum (`author`, `admin`) | |

Indexes: `(cabal_id, created_at DESC, id DESC) WHERE proposal_id IS NULL` for the chat channel, `(proposal_id, created_at)` for proposal threads, `(parent_id, created_at, id)` for replies.

**What gets harder**
- Postgres can't check that a reply sits in the same proposal thread as its parent. The FK on `proposal_id` can't help, because NULL skips the check. The app checks it today (`domain/chat.go:93` `ValidateReply`). Keep that check.
- The chat channel and the proposal threads share one table and one index set. The partial indexes keep the chat query as narrow as it is now.
- `cabal_messages.also_in_channel` (post a reply into the channel too) has no equivalent in comments. Drop it unless you want it in the MVP.
- `reports.kind` loses one value: `message` and `comment` become just `comment`.

**Go duplication this removes** (measured line counts)
- Post: `social/app/post_chat_message.go` (384) and `social/app/create_comment.go` (422).
- HTTP: `social/adapters/chat_http.go` (513) and `social/adapters/comments_http.go` (426).
- Read: `social/app/chat_reads.go` (553) and `social/app/list_comments_query.go` (213).
- Delete: `delete_chat_message.go` and `delete_comment.go`. Admin removal: `remove_chat_message.go` and `remove_comment.go`.
- Body rules: `domain/chat.go` `ChatBody` / `ParseChatBody` and `domain/comment.go` `CommentBody` / `ParseCommentBody`.
- The copy machinery in `queries/social/chat.sql`: `InsertChatCommentCopy`, `SoftDeleteChatCopyOfComment`, `ListProposalChatReplies`, `ProposalChatReplyStats`, `GetProposalCardOfComment`.
- The feed indirection in `queries/social/comments.sql`: `InsertFeedReply`, `DeleteFeedCommentItem`, `GetProposalFeedItem`. Comments hung off `feed_objects`, not off proposals.
- The three parallel reaction paths (`react_chat_message.go`, `react_comment.go`, `react_feed_item.go`) and the two poll paths (`vote_chat_poll.go`, `vote_comment_poll.go`) are deleted by P3c and P3d anyway. If reactions come back, one `comment_reactions (comment_id, user_id, emoji)` table serves both chat and proposals.

**Keep `chat_seen` separate.** It is one read cursor per person per cabal, written on every open, with a different write rate from messages. Proposal threads don't need one.

## 2. Votes: one `ballots` row per eligible voter

**Collapse.** `proposal_voters` (who may vote) and `votes` (who voted what) become one table. Every read today joins the two: `queries/governance/ballots.sql:2-14`, `get_proposal.sql:16-31`, `dashboard.sql:30-33`, `invite_preview.sql:15`.

| Column | Type | Notes |
|---|---|---|
| `proposal_id` | uuid FK `proposals` | PK part |
| `voter_id` | uuid FK `users` | PK part |
| `choice` | enum `vote_choice` (`yes`, `no`) NULL | NULL = not voted yet |
| `cast_at` | timestamptz NULL | CHECK `(choice IS NULL) = (cast_at IS NULL)` |

- **Gains integrity.** Today nothing in the schema stops a vote from someone outside the voter list, because `votes` has no FK to `proposal_voters`. With one row, a vote is an `UPDATE` on an existing row, so an outsider has no row to update.
- `votes.changed` and `votes.first_cast_at` go with GOV1 (no vote undo).
- Hot rows: none new. Each voter writes only their own row.

## 3. Wallets: one `wallets` table for people and pots

**Collapse.** `user_wallets` and `treasury_wallets` have the same four columns (owner, `privy_wallet_id`, `address`, `created_at`).

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | |
| `owner_kind` | enum `wallet_owner` (`user`, `cabal`) | |
| `user_id` | uuid NULL FK `users`, UNIQUE | |
| `cabal_id` | uuid NULL FK `cabals`, UNIQUE | CHECK exactly one of the two owners is set and matches `owner_kind` |
| `privy_wallet_id` | text UNIQUE | |
| `address` | text UNIQUE | |
| `created_at` | timestamptz | |

- **Gains.** "Is this address ours, and whose?" becomes one lookup. The deposit watcher asks it today (the candidate status `ours`), and external-deposit detection asks it too.
- **Risk to watch.** Signing code must always look a wallet up by owner column, never by address alone, so a user payout can't sign from a pot. The two FKs make that the natural query.
- The EVM columns on `user_wallets` go with D4.
- Queries today: `queries/identity/{users,port,get_me,qa_pot,sweep_sources}.sql` and `queries/cabal/treasury_wallets.sql`.

## 4. Deposits: candidates become a status on `deposits`

**Collapse.** `deposit_candidates` and `deposits` share the key `(tx_signature, wallet_address)`. A candidate is a deposit that hasn't been decided yet.

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | |
| `tx_signature`, `wallet_address` | text | UNIQUE together, as today. This is the guard against crediting twice |
| `user_id` | uuid FK `users` | |
| `status` | enum `deposit_status` (`pending`, `credited`, `not_deposit`, `ours`) | |
| `source` | enum (`webhook`, `poller`, `recovery`) | `stream` becomes `webhook` under FUN3 |
| `amount_micros` | numeric(20,0) NULL | CHECK `status = 'credited'` implies amount > 0 and `credited_at` set |
| `slot`, `block_time`, `seen_at`, `credited_at`, `resolved_at` | | |

- Crediting becomes one guarded update, `UPDATE ... SET status = 'credited' WHERE status = 'pending'`, inside the same transaction as the `user_txns` insert. A rerun finds no pending row and does nothing.
- Go: `funding/app/candidate_recorder.go`, `deposit_candidate_resolver.go` and `credit_deposit.go` write one table instead of two.

**Keep `external_deposits` separate.** It covers USDC sent straight to a pot, which gets bounced (FUN2). It has its own lifecycle (`bouncing`, `returned`, `bounce_failed`, `held`), a signed bounce transaction, any token mint, and a sender address. Merging it into `deposits` would leave a table of nullable columns that apply to only one kind of row.

## 5. Chain watching: one `watched_accounts` table

**Collapse, as part of the FUN3 watcher rewrite.** Four cursor tables track "how far have we read this address's history": `deposit_watch_wallets` and `deposit_watch_accounts` for users, and `treasury_watch_cursors` and `treasury_token_account_cursors` for pots. Under FUN3, one webhook handler plus one backstop poller serves every address we own, so one table fits.

| Column | Type | Notes |
|---|---|---|
| `address` | text PK | A wallet or a token account |
| `kind` | enum (`wallet`, `token_account`) | |
| `wallet_id` | uuid FK `wallets` | Owner comes from the wallet (section 3), so no second owner arc is needed |
| `state` | enum (`missing`, `open`, `closed`, `foreign`) | From `deposit_watch_accounts.state` |
| `last_signature`, `last_slot` | text, bigint | The cursor both sides keep today |
| `last_amount` | numeric(20,0) | Balance at last read, to spot a rise |
| `dirty_at` | timestamptz NULL | Set by the webhook. Replaces the `dirty_gen` and `clean_gen` pair |
| `recovery_due_at`, `scanned_at` | timestamptz | Backstop poller schedule |
| `opening_micros`, `residual_streak`, `reconcile_due_at` | | Only if the user reconcile survives the rewrite |

- **What gets harder.** The user scanner keeps pagination state today (`page_before`, `page_top_signature`, `recovery_before`, `history_floor`). If the backstop poller still pages through history, those columns come back and stay NULL for pot rows.
- The two treasury cursors already share a shape. Merge those two even if the FUN3 rewrite slips.
- Go: `funding/app/deposit_watch*.go` (4 files), `deposit_rescan.go`, `detect_external_deposit.go`, `treasury_reconcile.go`, and `queries/funding/external_deposits.sql:18-21,84-89`.

## 6. Withdrawals: the authorization becomes the first status

**Collapse.** A `withdrawal_authorizations` row holds the same amount and address as the withdrawal it unlocks, and it is used once (`consumed_by` UNIQUE). Make it the withdrawal's first state.

- `withdrawals.status` becomes enum `withdrawal_status` (`authorized`, `created`, `submitted`, `confirmed`, `failed`, `expired`).
- Added columns: `auth_session_id text` (the Privy session claim, which still exists under IDE2) and `authorized_until timestamptz`.
- Using it: `UPDATE withdrawals SET status = 'created' WHERE id = $1 AND status = 'authorized' AND authorized_until > now()`. Only one caller can win that update.
- **Possible bonus (inferred, not tested):** the cut plan flags that two concurrent withdraw replays can both sign (`funding/app/withdraw.go:108`). With one row, only one replay can move it out of `authorized`.
- The EVM columns (`destination_kind`, `network`, `evm_address`, `privy_action_id`) go with D4.
- Go: `funding/app/withdraw_step_up.go` and `withdraw.go` share one table. `queries/funding/withdrawal_authorizations.sql` goes away.

## 7. Cash-out: the sell plan becomes a column on the job

**Collapse `cashout_sell_plans` into `cash_out_jobs.sell_legs jsonb`.** Same key (`job_id`), same lifetime, written once. Go: `queries/trading/cashout.sql:2,7`.

**Keep `cash_out_payouts` and `cash_out_sells` separate.**
- `cash_out_payouts` holds one row per signing attempt, and its unique index allows only one live attempt per job. That is the guard against paying twice.
- `cash_out_sells` is keyed by `swap_id` and books each sale's USDC to the job exactly once. It looks like a copy of `swaps`, but it is treasury's idempotency record for a money credit, written by a different module from the one that owns swaps.

## 8. Market: listings and volumes fold into `assets`

**Collapse.** With Solana and xStocks only (D4, MAR2), `asset_listings` has one row per asset. `assets` already repeats two of its columns (`issuer_tradable`, `tradable_override`). `asset_volumes` has one row per mint.

- Keep on `assets`: `id`, `symbol`, `mint`, `decimals`, `display_name`, `logo_url`, the UI multiplier columns, `issuer_tradable`, `tradable_override`, `popular_rank`, `verified_at`, `enabled`.
- Add `volume_24h_micros` and `volume_as_of` from `asset_volumes`.
- `issuer` narrows to `xstocks` (or goes). `kind` loses `pre_ipo`. `company_key` goes with D3.
- `cabal_positions.listing_id` goes.

**Keep `price_points`, `price_day_ranges` and `cabal_value_snapshots` separate.** They have different grains (a tick, a day, a pot over time) and different thinning rules (`queries/ranking/thinning.sql`).

## 9. Cabal lifecycle: wind-down and pause become columns on `cabals`

**Collapse `cabal_winddowns` into `cabals`.** The app already folds the two tables into one lifecycle value (`queries/cabal/cabals.sql:38-44`, `FindCabalLifecycle`).

- `cabals.status` becomes enum `cabal_status` (`active`, `winding_down`, `closed`).
- Added columns: `banned_at`, `wind_down_started_at`, `wind_down_attempts int`, `closed_at`.
- Reopening a closed pot when new money lands (`treasury/app/fund_mint.go:122`) becomes `closed` to `winding_down`.
- **Hot row.** The wind-down worker writes an attempt counter on the `cabals` row that every request reads. It writes once per backoff step, so this is fine.

**Collapse per-cabal pauses into `cabals.paused_at`, `paused_by` and `pause_note`.**
- Nothing in the app inserts the `external_deposit` pause reason. It exists only in the enum (`funding/domain/pause.go:15`, `funding/app/paused_cabals_gauge.go:26`). FUN2 bounces those deposits, so only ops pauses are left.
- Pause history moves to `admin_actions`.
- The global pause (the `cabal_pauses` row with `cabal_id` NULL) can't live on a cabal row. It moves to `ops_settings` (section 11).
- Go: `funding/app/pause_cabal.go`, `funding/adapters/admin_pauses.go`, `queries/funding/pauses.sql` (45 lines of lock, insert and resolve) shrink to a column update.

**Add `cabals.join_code`.** CAB4 keeps joining by code, but `invite_code` was dropped in `20261008184604`, and no other code column exists.

## 10. Ops audit: one `admin_actions` log

**Collapse `swap_operator_actions` into `admin_actions`.** Both record "who did what to which row and why". `admin_actions` already has `target_type`, `target_id`, `before` and `after`.

- `action` becomes an enum covering `cabal_pause`, `cabal_unpause`, `cabal_ban`, `swap_unpark`, `swap_fail_parked`, `swap_force_resolve`, `dead_letter_redrive`, `dead_letter_discard`, and the rest. `retry_bridge_back`, `return_evm_cash` and `choose_arrival` go with D4.
- `target_type` becomes an enum (`cabal`, `swap`, `user`, `comment`, `dead_letter`, `report`).
- **What is lost.** The FK from the audit row to `swaps`. An audit log should outlive what it points at, so that is acceptable.
- `approved_by` goes with OPS1.
- Go: `trading/app/force_resolve_swap.go` and `resolve_parked_swap.go` write through the same audit call the admin module uses. `queries/trading/operator_actions.sql` goes away.

## 11. Small singletons: `ops_settings`

**Collapse `notify_reminder_cursor` and the global pause into `ops_settings (name text PK, value jsonb, updated_at, updated_by)`.**
- `notify_reminder_cursor` holds one row (`vote_reminders`, `notify/app/vote_reminder.go:25`), and the vote-left reminder (kept by GOV2) needs it.
- The global pause needs a switch you can flip without a deploy.
- Parse `value` into a typed struct at the read site, so the jsonb never travels through the code untyped.

## 12. Notification toggles: a column on `users`

**Optional collapse.** NOT2 settles on four toggles, one per MVP push kind. `notification_preferences` becomes `users.push_off push_kind[] NOT NULL DEFAULT '{}'`, with enum `push_kind` (`proposal_opened`, `vote_closing`, `trade_done`, `money`, `replies`). The push path reads the user row it already loads. Adding a kind is an `ALTER TYPE ... ADD VALUE` either way. Keeping the table is also fine. This is the weakest of the twelve.

## Rejected: merges that trade away safety for fewer tables

**Keep these separate.** Each looks like a sibling pair, but the merge costs more than it saves.

| Pair | Verdict | Why |
|---|---|---|
| `user_txns` + `user_txn_entries` vs `cabal_txns` + `cabal_txn_entries` | Keep | Two books with different accounts (`wallet`, `external`, `cabal`, `holder`, `issuer` vs `treasury`, `venue`, `members`, `fees`). The pot book has a per-cabal sequence (`cabal_txns_cabal_seq`) taken under `LockCabal`. One table would need a balance check per book inside each transaction, and a bug there would mix money across books |
| `user_positions` vs `cabal_positions` | Keep | Different things: shares a person holds in a pot, and token units a pot holds |
| `idempotency_keys` vs `money_intents` | Keep | Same key, different retention. Idempotency keys are swept by `created_at`. `money_intents` must last forever, so an expired key can't replay a payment |
| One outbound-transaction table for `fund_transfers`, `withdrawals`, `cash_out_payouts`, `relayer_sol_topups` and the `external_deposits` bounce | Keep | Each row's CHECKs tie the signed transaction to that row's business status (for example, `fund_transfers` must have `signed_tx` once submitted, and `refunded` needs a refund signature). Moving the transaction to another table turns those single-row checks into app code. The crash tests are written per table |
| `cash_out_sells` into `swaps` | Keep | See section 7: it is treasury's guard against booking a sale twice |
| `external_deposits` into `deposits` | Keep | See section 4 |
| `events`, `event_deliveries`, `dead_letters` | Keep | Outbox, consumer dedupe and failed deliveries. Three jobs with three retention rules |
| `rate_limit_buckets` | Keep | Hot key-value counter. Must stay small and separate |
| `leaderboard_runs` into `leaderboard_entries` | Keep | The run row holds `rev` and `prices_as_of` once per run, not once per entry |
| `ranking_triggers` | Keep | A small queue of pots whose rank needs recomputing. Folding it into NATS is possible but not a table collapse |
| `relayer_sol_topups` vs `relayer_sponsor_reservations` | Keep | One is a chain transfer, the other a spending limit per scope |
| `reports` | Keep | Already one table with a kind. It only loses the `message` value |
| `cabal_access_requests` | Keep | Already one table for requests and invites (`direction`) |

## Strings that should be enums

**Use Postgres enum types for kinds and states, so sqlc generates the Go constants.** The hand-written string constants in each `domain/` package then go away. Several of these columns have no CHECK at all today.

- **No check today:** `proposals.kind`, `proposals.status`, `notifications.kind`, `notifications.category`, `notifications.interruption_level`, `admin_actions.action`, `admin_actions.target_type`, `leaderboard_entries.board`, `leaderboard_entries.range`, `price_points.source`, `ranking_triggers.reason`, `swaps.parked_code`, `fund_transfers.fail_code`, `withdrawals.fail_code`, `cash_out_jobs.result_code`, `dead_letters.code`.
- **A number pretending to be a state:** `idempotency_keys.status smallint CHECK IN (1, 2)` becomes enum (`claimed`, `completed`).
- **A CHECK that churns:** `swap_operator_actions.action` was rewritten 5 times, `feed_objects.kind` 3 times and `swaps.failure_code` 3 times. An enum `ADD VALUE` is one line.
- **Candidates for one shared type:** `swaps.action` and `proposals.kind` (`buy`, `sell`), and the choice column on ballots.
- **Keep as text:** `events.type` and `events.aggregate_type` (open-ended, owned by the bus config), and `dead_letters.handler` and `subject`.
- **Trade-off:** Postgres can't drop an enum value without recreating the type. For a value you expect to retire soon, a CHECK is cheaper.

## Columns to leave out of the new schema

**The rebuild starts clean, so these dead columns never need a drop migration.**
- `users`: `phone_e164`, `phone_hash`, `phone_verified_at`, `x_user_id`, `x_username`, `x_linked_at` (flows 01b, 01c); `auth_state` and `auth_state_changed_at` (IDE1); `last_nudged_at`, `nudge_count` (flow 28); `sessions_valid_after` (IDE2); `handle_changed_at` (IDE4); `share_performance` (share card). `account_status = 'deleted'` and `deleted_at` say the same thing twice, so keep one.
- `cabals`: `show_sides`, `show_sides_changed_at` (GOV4 proposed).
- `proposals`: `rule_change` (flow 38), `network` (D4), `price_comparison` (TRA1), `sides_after_close` (GOV4).
- `cabal_members`: `sort_index` (flow 36), and the `admin` role (CAB2).
- `events.actor_type`: the `agent` value.
- `notifications.broadcast_id`, `notifications.item_key` (catch-up).

## If D2 keeps right calls, the count is 51, not 47

**Keeping right calls adds back 8 tables (70 after cuts). The 12 collapses above plus these 4 bring it to 51** (measured with `count_d2.py` in the same folder).
- `call_board_entries` becomes rows in `leaderboard_entries` with a `metric` enum (`return`, `right_calls`) and nullable call columns.
- `call_board_runs` folds into `leaderboard_runs`.
- `call_board_triggers` folds into `ranking_triggers`.
- `cabal_calls` folds into `calls` (same `proposal_id` key).
- Keep `calls`, `call_voters`, `call_board_baselines` and `call_board_closed`.
- This part is inferred from the schemas only. The ranking code (`ranking/app/call_board*.go`, `read_call_board.go`, `calls_*.go`) was not read closely.

## The final 47 tables

**Identity and social graph**
- `users`: a person, their handle, profile, account status and push toggles.
- `wallets`: the Privy Solana wallet of a person or a pot.
- `device_tokens`: APNs tokens per device.
- `user_blocks`: who blocked whom (App Store 1.2).

**Cabals and governance**
- `cabals`: a pot, its rules, join code, lifecycle status and pause.
- `cabal_members`: membership, role (creator or member), voting right and suspension.
- `cabal_access_requests`: join requests and handle invites.
- `proposals`: a buy or sell proposal and its outcome.
- `ballots`: one row per eligible voter, with their choice once cast.

**Talk and moderation**
- `comments`: cabal chat and proposal threads, including system replies.
- `chat_seen`: each person's read position in each cabal chat.
- `reports`: user reports of comments, people and cabals.

**Money in and out**
- `deposits`: every USDC transfer seen to a person's wallet, and whether it was credited.
- `watched_accounts`: the chain read cursor for every address we own.
- `external_deposits`: money sent straight to a pot, and its bounce.
- `onramp_sessions`: card deposits through the Privy onramp.
- `fund_transfers`: moving USDC from a person's balance into a pot, with refund.
- `withdrawals`: sending USDC out, from step-up authorization to confirmation.
- `cash_out_jobs`: cashing out part or all of a stake, with the sell plan.
- `cash_out_sells`: each sale booked to a cash-out job, once.
- `cash_out_payouts`: each signing attempt to pay a cash-out.

**Trading**
- `swaps`: each Jupiter swap, from quote to confirmation or failure.

**Ledger and holdings**
- `user_txns`: a person's ledger transactions.
- `user_txn_entries`: the balanced entries of each person's transaction.
- `cabal_txns`: a pot's ledger transactions, in sequence.
- `cabal_txn_entries`: the balanced entries of each pot transaction.
- `user_positions`: shares a person holds in a pot.
- `cabal_positions`: token units and cost basis a pot holds.

**Market and rankings**
- `assets`: the xStocks catalog, with tradability and 24-hour volume.
- `price_points`: price ticks per mint.
- `price_day_ranges`: daily high and low per mint.
- `cabal_value_snapshots`: a pot's value over time, for charts and returns.
- `leaderboard_runs`: one row per board rebuild.
- `leaderboard_entries`: ranked cabals and people per range.
- `ranking_triggers`: pots waiting for a rank recompute.

**Notifications**
- `notifications`: each push, its state and its dedupe key.

**Relayer**
- `relayer_sol_topups`: SOL top-ups to fee-payer wallets.
- `relayer_sponsor_reservations`: reserved fee spend per user, destination and global scope.

**Platform**
- `events`: the outbox every module publishes through.
- `event_deliveries`: which consumer handled which event.
- `dead_letters`: failed deliveries waiting for an operator.
- `idempotency_keys`: stored replies for retried requests.
- `money_intents`: the permanent binding of a request key to one money operation.
- `rate_limit_buckets`: token buckets per key.

**Ops**
- `admin_actions`: audit log of every operator action, swap fixes included.
- `admin_service_tokens`: tokens for the admin web app and scripts.
- `ops_settings`: named switches and cursors (global pause, vote-reminder cursor).

## Target: 24 tables (owner approved 2027-01-01)

**The owner picked a deeper collapse than the 47 above. The 47-table list stays as the safe fallback.** Column shapes checked for the money tables; the rest is judgment.

### The ten extra collapses (47 -> 24)

1. **One ledger (4 -> 2).** `user_txns`+`cabal_txns` have identical columns, as do their entry tables; only the account names differ. New `ledger_txns` + `ledger_entries`; each entry carries `owner_kind` (user|cabal), `owner_id`, `account`, `asset`, `amount`. A fund transfer becomes one balanced transaction instead of one per side. Per-pot `seq` stays a column; the lock stays on the `cabals` row.
2. **Positions become balances (2 -> 1).** `user_positions` and `cabal_positions` are running totals of the ledger. One `balances` table keyed by (owner_kind, owner_id, account, asset), rebuildable from the ledger.
3. **Signed outgoing transactions (4 -> 1).** `withdrawals`, `fund_transfers`, `cash_out_payouts` and `relayer_sol_topups` all store a signed tx, its signature, a status and the block height after which it expires. One `chain_txs` with a `kind` enum, a per-kind CHECK, and a partial unique index for one live attempt per operation.
4. **Money requests (8 -> 1).** `deposits`, `external_deposits`, `onramp_sessions`, `cash_out_jobs`, `cash_out_sells`, `swaps`, `money_intents` and the deposit status become one `money_ops` table: `kind` (deposit, bounce, onramp, fund, withdraw, cash_out, swap), `status` enum, `parent_id` (a cash-out sell is a swap whose parent is the cash-out), unique request key (replaces `money_intents`), and unique (parent_id, swap) to keep a sell from being credited twice. **Riskiest merge:** per-kind required columns need CHECKs; money property tests and ledger replay must pass before it counts.
5. **Chain cursor onto wallets (2 -> 1).** `watched_accounts` becomes a `last_signature` column on `wallets`.
6. **Member lifecycle (3 -> 1).** `cabal_access_requests` (direction + pending/approved/denied/revoked/expired) folds into `cabal_members.status` (invited, requested, active, removed, expired). `chat_seen` becomes `cabal_members.last_seen_at`.
7. **History (3 -> 1).** `price_points` and `cabal_value_snapshots` become `value_points` (subject_kind asset|cabal, subject_id, ts, value). `price_day_ranges` becomes a query.
8. **Leaderboard as a materialized view (3 -> 0).** Drops `leaderboard_runs`, `leaderboard_entries`, `ranking_triggers`; refresh each minute. Fine at MVP scale.
9. **Platform (6 -> 3).** Dead letters become a `dead` status plus `error` on `event_deliveries`. Rate-limit buckets move to NATS KV (only if limits may live outside Postgres). Keep `events`, `idempotency_keys`.
10. **Admin tokens (1 -> 0).** One operator (OPS1): Privy login plus an admin flag on `users`.

### The 24 tables

- **People:** `users`, `wallets`, `device_tokens`, `user_blocks`
- **Cabals:** `cabals`, `cabal_members`, `proposals`, `ballots`
- **Talk:** `comments`, `reports`
- **Money:** `money_ops`, `chain_txs`, `ledger_txns`, `ledger_entries`, `balances`, `relayer_sponsor_reservations`
- **Market:** `assets`, `value_points`
- **Push:** `notifications`
- **Platform:** `events`, `event_deliveries`, `idempotency_keys`
- **Ops:** `admin_actions`, `ops_settings`

### Feed and follows are back (owner, 2027-01-01): 24 -> 28

- **`feed_items`** <- `feed_objects`. Kind enum (proposal, trade, price_move, cabal_created, member_joined, reply, threshold), ref kind + ref id, search vector. Proposal threads hang off the proposal's feed item.
- **`comments`** gains a `feed_item_id` foreign key; `feed_comments` already merged here.
- **`reactions`** <- `feed_likes` + `feed_reactions`. A like is one fixed emoji.
- **`follows`** kept. Trim `source` to profile, cabal, feed, suggested (phone, x, referral are cut).
- **`mutes`** <- `feed_mutes` (kind, cabal, asset, user, item).
- **Dropped:** `feed_cabals`, `feed_memberships`. They copy `cabals` and `cabal_members`; read those directly. `contact_matches` stays cut.
- **Option, 28 -> 27:** fold `user_blocks` into `mutes` with a level (mute or block) on user targets. Blocks have stronger rules (App Store 1.2: hide both ways), so only if the query stays one index lookup.
- **Open:** friends board (ranks people you follow). Needs no table if it is a filter on the leaderboard view.

### Where it stops, and the cost

- **Stop at 24.** Folding the ledger into `money_ops`, or reports and blocks into `comments`, loses database checks or the double-entry rule. `device_tokens` and `user_blocks` hold many rows per person.
- **Cost:** money code becomes a rewrite, not a port. Rebuild the money property tests, ledger replay and crash-point tests with it.
- **D2:** keeping right calls adds 2-3 tables.

## What this study did not check

- No migration was applied. The column lists come from replaying `CREATE` and `ALTER` statements with a script, and `ALTER TYPE`, views and functions were not traced.
- The Go paths are from file names, `-- name:` lines and targeted reads, not from reading every handler. The line counts are `wc -l`.
- The claim that the withdrawal merge fixes the double-sign risk is inferred, not tested.
