CREATE TYPE owner_kind AS ENUM ('user', 'cabal');
CREATE TYPE push_kind AS ENUM ('proposal_opened', 'vote_closing', 'trade_done', 'money', 'replies');
CREATE TYPE apns_environment AS ENUM ('sandbox', 'production');

CREATE TYPE cabal_status AS ENUM ('active', 'winding_down', 'closed');
CREATE TYPE pause_reason AS ENUM ('ops', 'reconcile_deficit', 'swap_stuck');
CREATE TYPE join_mode AS ENUM ('open', 'request');
CREATE TYPE voter_mode AS ENUM ('all', 'list');
CREATE TYPE vote_threshold AS ENUM ('majority', 'unanimous');
CREATE TYPE member_role AS ENUM ('creator', 'member');
CREATE TYPE member_status AS ENUM ('invited', 'requested', 'active', 'removed', 'expired');

CREATE TYPE trade_side AS ENUM ('buy', 'sell');
CREATE TYPE vote_choice AS ENUM ('yes', 'no');
CREATE TYPE proposal_status AS ENUM (
  'open', 'passed', 'failed', 'expired', 'withdrawn', 'voided', 'executed', 'execution_blocked'
);

CREATE TYPE feed_item_kind AS ENUM (
  'proposal', 'trade', 'price_move', 'cabal_created', 'member_joined', 'reply', 'threshold'
);
CREATE TYPE feed_ref_kind AS ENUM ('proposal', 'swap', 'price_move', 'cabal', 'membership', 'comment');
CREATE TYPE comment_thread AS ENUM ('cabal_chat', 'proposal', 'feed');
CREATE TYPE comment_author AS ENUM ('user', 'system');
CREATE TYPE comment_deleter AS ENUM ('author', 'admin');
CREATE TYPE system_outcome AS ENUM ('trade_confirmed', 'trade_failed', 'proposal_failed', 'proposal_expired');
CREATE TYPE follow_source AS ENUM ('profile', 'cabal', 'feed', 'suggested');
CREATE TYPE report_reason AS ENUM ('spam', 'abuse', 'other');
CREATE TYPE report_status AS ENUM ('open', 'resolved');

CREATE TYPE op_kind AS ENUM ('deposit', 'bounce', 'onramp', 'fund', 'withdraw', 'cash_out', 'swap', 'refund');
CREATE TYPE op_status AS ENUM (
  'authorized', 'created', 'opened', 'queued', 'waiting', 'blocked', 'detected', 'held',
  'selling', 'paying', 'signing', 'submitted', 'landed', 'stuck', 'refunding',
  'credited', 'confirmed', 'settled', 'completed', 'bounced', 'refunded', 'cancelled', 'expired', 'failed'
);
CREATE TYPE chain_kind AS ENUM ('fund', 'withdraw', 'payout', 'bounce', 'refund', 'swap', 'topup');
CREATE TYPE chain_status AS ENUM ('signed', 'sent', 'landed', 'failed', 'expired');
CREATE TYPE ledger_account AS ENUM (
  'wallet', 'held', 'shares', 'treasury', 'venue', 'inbound', 'cashout', 'quarantine', 'issued', 'external'
);
CREATE TYPE ledger_txn_kind AS ENUM (
  'deposit',
  'withdraw_hold', 'withdraw_land', 'withdraw_release',
  'fund_hold', 'fund_release', 'fund_land', 'fund_mint', 'refund_land',
  'bounce_detect', 'bounce_land',
  'cash_out_start', 'cash_out_sell', 'cash_out_return', 'cash_out_pay',
  'swap_reserve', 'swap_fill', 'swap_release'
);
CREATE TYPE sponsor_scope AS ENUM ('user', 'destination', 'global');

CREATE TYPE value_subject AS ENUM ('asset', 'cabal');
CREATE TYPE leaderboard_subject AS ENUM ('cabal', 'person', 'member');
CREATE TYPE leaderboard_range AS ENUM ('1H', '1D', '1W', '1M', 'ALL');

CREATE TYPE notification_status AS ENUM ('pending', 'sent', 'failed');

CREATE TYPE actor_kind AS ENUM ('user', 'admin', 'system');
CREATE TYPE delivery_status AS ENUM ('done', 'dead', 'discarded');
CREATE TYPE idempotency_status AS ENUM ('claimed', 'completed');

CREATE TYPE admin_action_kind AS ENUM (
  'cabal_pause', 'cabal_resume', 'pause_all', 'resume_all', 'cabal_ban',
  'user_ban', 'user_unban', 'admin_grant', 'admin_revoke', 'dev_user_create', 'dev_user_delete',
  'proposal_void', 'report_resolve', 'comment_remove',
  'fund_refund', 'swap_force_resolve', 'dead_letter_redrive', 'dead_letter_discard',
  'asset_update', 'prices_backfill', 'app_config_set'
);
CREATE TYPE admin_target_kind AS ENUM (
  'cabal', 'user', 'proposal', 'report', 'comment', 'money_op', 'dead_letter', 'asset', 'setting'
);
CREATE TYPE ops_setting_name AS ENUM ('global_pause', 'app_config');

-- identity

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  privy_user_id text NOT NULL UNIQUE,
  handle text UNIQUE CHECK (handle ~ '^[a-z0-9_]{3,20}$'),
  display_name text NOT NULL DEFAULT '',
  photo_key text,
  is_admin boolean NOT NULL DEFAULT false,
  push_off push_kind[] NOT NULL DEFAULT '{}',
  banned_at timestamptz,
  deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT users_tombstone_is_blank CHECK (
    deleted_at IS NULL OR (handle IS NULL AND display_name = '' AND photo_key IS NULL AND NOT is_admin)
  )
);

CREATE TABLE device_tokens (
  token text PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users (id),
  environment apns_environment NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX device_tokens_user_idx ON device_tokens (user_id);

CREATE TABLE user_blocks (
  blocker_id uuid NOT NULL REFERENCES users (id),
  blocked_id uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (blocker_id, blocked_id),
  CONSTRAINT user_blocks_not_self CHECK (blocker_id <> blocked_id)
);

CREATE INDEX user_blocks_blocked_idx ON user_blocks (blocked_id);

-- cabal

CREATE TABLE cabals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL CHECK (char_length(name) BETWEEN 3 AND 40),
  picture_key text,
  creator_id uuid NOT NULL REFERENCES users (id),
  join_code text NOT NULL UNIQUE CHECK (join_code ~ '^[A-HJKMNP-Z2-9]{8}$'),
  join_mode join_mode NOT NULL,
  voter_mode voter_mode NOT NULL,
  threshold vote_threshold NOT NULL,
  proposal_expiry_seconds int NOT NULL CHECK (proposal_expiry_seconds IN (3600, 86400, 604800)),
  slippage_bps int NOT NULL DEFAULT 100 CHECK (slippage_bps BETWEEN 1 AND 300),
  max_trade_bps int NOT NULL DEFAULT 10000 CHECK (max_trade_bps BETWEEN 100 AND 10000),
  status cabal_status NOT NULL DEFAULT 'active',
  banned_at timestamptz,
  wind_down_started_at timestamptz,
  closed_at timestamptz,
  pause_reasons pause_reason[] NOT NULL DEFAULT '{}',
  paused_at timestamptz,
  paused_by uuid REFERENCES users (id),
  pause_note text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT cabals_status_times CHECK (
    (status = 'active') = (banned_at IS NULL)
    AND (status = 'active') = (wind_down_started_at IS NULL)
    AND (status = 'closed') = (closed_at IS NOT NULL)
  ),
  CONSTRAINT cabals_pause_shape CHECK (
    (cardinality(pause_reasons) = 0) = (paused_at IS NULL)
    AND (paused_at IS NOT NULL OR (paused_by IS NULL AND pause_note IS NULL))
  )
);

CREATE TABLE cabal_members (
  cabal_id uuid NOT NULL REFERENCES cabals (id),
  user_id uuid NOT NULL REFERENCES users (id),
  role member_role NOT NULL DEFAULT 'member',
  status member_status NOT NULL,
  can_vote boolean NOT NULL DEFAULT true,
  invited_by uuid REFERENCES users (id),
  expires_at timestamptz,
  joined_at timestamptz,
  last_seen_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (cabal_id, user_id),
  CONSTRAINT cabal_members_invite_shape CHECK (
    status <> 'invited' OR (invited_by IS NOT NULL AND expires_at IS NOT NULL)
  ),
  CONSTRAINT cabal_members_active_joined CHECK (status <> 'active' OR joined_at IS NOT NULL),
  CONSTRAINT cabal_members_creator_active CHECK (role <> 'creator' OR (status = 'active' AND can_vote))
);

CREATE INDEX cabal_members_user_idx ON cabal_members (user_id, status);

CREATE UNIQUE INDEX cabal_members_one_creator_key ON cabal_members (cabal_id) WHERE role = 'creator';

CREATE INDEX cabal_members_invite_expiry_idx ON cabal_members (expires_at) WHERE status = 'invited';

-- identity

CREATE TABLE wallets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_kind owner_kind NOT NULL,
  user_id uuid UNIQUE REFERENCES users (id),
  cabal_id uuid UNIQUE REFERENCES cabals (id),
  privy_wallet_id text NOT NULL UNIQUE,
  address text NOT NULL UNIQUE,
  cursors jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(cursors) = 'object'),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT wallets_one_owner CHECK (
    (owner_kind = 'user') = (user_id IS NOT NULL) AND (owner_kind = 'cabal') = (cabal_id IS NOT NULL)
  )
);

-- market

CREATE TABLE assets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  symbol text NOT NULL,
  mint text NOT NULL UNIQUE,
  decimals smallint NOT NULL CHECK (decimals BETWEEN 0 AND 18),
  display_name text NOT NULL,
  logo_url text,
  ui_multiplier_num bigint NOT NULL DEFAULT 1 CHECK (ui_multiplier_num > 0),
  ui_multiplier_den bigint NOT NULL DEFAULT 1 CHECK (ui_multiplier_den > 0),
  ui_multiplier_next_num bigint CHECK (ui_multiplier_next_num > 0),
  ui_multiplier_next_den bigint CHECK (ui_multiplier_next_den > 0),
  ui_multiplier_next_at timestamptz,
  issuer_tradable boolean NOT NULL,
  tradable_override boolean,
  popular_rank smallint,
  verified_at timestamptz,
  enabled boolean NOT NULL DEFAULT false,
  volume_24h_micros numeric(38, 0) CHECK (volume_24h_micros >= 0),
  volume_as_of timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT assets_ui_multiplier_next_whole CHECK (
    num_nonnulls(ui_multiplier_next_num, ui_multiplier_next_den, ui_multiplier_next_at) IN (0, 3)
  ),
  CONSTRAINT assets_volume_whole CHECK ((volume_24h_micros IS NULL) = (volume_as_of IS NULL)),
  CONSTRAINT assets_enabled_is_verified CHECK (NOT enabled OR verified_at IS NOT NULL)
);

CREATE UNIQUE INDEX assets_symbol_key ON assets (symbol) WHERE issuer_tradable;

CREATE TABLE value_points (
  subject_kind value_subject NOT NULL,
  subject_id uuid NOT NULL,
  ts timestamptz NOT NULL,
  value numeric(38, 0) NOT NULL CHECK (value >= 0),
  total_shares numeric(38, 0) CHECK (total_shares >= 0),
  cabal_seq bigint CHECK (cabal_seq >= 0),
  PRIMARY KEY (subject_kind, subject_id, ts),
  CONSTRAINT value_points_cabal_shape CHECK (
    num_nonnulls(total_shares, cabal_seq) = CASE subject_kind WHEN 'cabal' THEN 2 ELSE 0 END
  )
);

-- governance

CREATE TABLE proposals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  cabal_id uuid NOT NULL REFERENCES cabals (id),
  proposer_id uuid NOT NULL REFERENCES users (id),
  side trade_side NOT NULL,
  asset_id uuid NOT NULL REFERENCES assets (id),
  amount numeric(38, 0) NOT NULL CHECK (amount > 0),
  quote_out_amount numeric(38, 0) NOT NULL CHECK (quote_out_amount > 0),
  quoted_at timestamptz NOT NULL,
  threshold_votes int NOT NULL,
  voter_count int NOT NULL,
  slippage_bps int NOT NULL CHECK (slippage_bps BETWEEN 1 AND 300),
  max_trade_bps int NOT NULL CHECK (max_trade_bps BETWEEN 100 AND 10000),
  status proposal_status NOT NULL DEFAULT 'open',
  expires_at timestamptz NOT NULL,
  closed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT proposals_threshold_reachable CHECK (threshold_votes BETWEEN 1 AND voter_count),
  CONSTRAINT proposals_closed_at CHECK ((status = 'open') = (closed_at IS NULL))
);

CREATE INDEX proposals_cabal_idx ON proposals (cabal_id, created_at DESC, id DESC);

CREATE INDEX proposals_open_expiry_idx ON proposals (expires_at) WHERE status = 'open';

CREATE INDEX proposals_open_proposer_idx ON proposals (proposer_id) WHERE status = 'open';

CREATE TABLE ballots (
  proposal_id uuid NOT NULL REFERENCES proposals (id),
  voter_id uuid NOT NULL REFERENCES users (id),
  choice vote_choice,
  cast_at timestamptz,
  PRIMARY KEY (proposal_id, voter_id),
  CONSTRAINT ballots_cast_whole CHECK ((choice IS NULL) = (cast_at IS NULL))
);

-- social

CREATE TABLE feed_items (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind feed_item_kind NOT NULL,
  ref_kind feed_ref_kind NOT NULL,
  ref_id uuid NOT NULL,
  cabal_id uuid REFERENCES cabals (id),
  actor_id uuid REFERENCES users (id),
  asset_id uuid REFERENCES assets (id),
  payload jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(payload) = 'object'),
  hidden_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (ref_id, ref_kind, kind),
  CONSTRAINT feed_items_proposal_has_cabal CHECK (kind <> 'proposal' OR cabal_id IS NOT NULL)
);

CREATE INDEX feed_items_newest_idx ON feed_items (created_at DESC, id DESC) WHERE hidden_at IS NULL;

CREATE INDEX feed_items_actor_idx ON feed_items (actor_id, created_at DESC, id DESC);

CREATE INDEX feed_items_cabal_idx ON feed_items (cabal_id);

CREATE TABLE comments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_kind comment_thread NOT NULL,
  cabal_id uuid REFERENCES cabals (id),
  feed_item_id uuid REFERENCES feed_items (id),
  thread_id uuid NOT NULL GENERATED ALWAYS AS (coalesce(feed_item_id, cabal_id)) STORED,
  parent_id uuid,
  author_kind comment_author NOT NULL DEFAULT 'user',
  author_id uuid REFERENCES users (id),
  system_outcome system_outcome,
  reply_to_user_id uuid REFERENCES users (id),
  mentioned_user_ids uuid[] NOT NULL DEFAULT '{}',
  body text CHECK (char_length(body) BETWEEN 1 AND 2000),
  created_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  deleted_by uuid REFERENCES users (id),
  deleted_by_kind comment_deleter,
  UNIQUE (thread_id, id),
  UNIQUE (feed_item_id, system_outcome),
  CONSTRAINT comments_parent_same_thread FOREIGN KEY (thread_id, parent_id) REFERENCES comments (thread_id, id),
  CONSTRAINT comments_thread_shape CHECK (
    (thread_kind = 'feed') = (cabal_id IS NULL) AND (thread_kind = 'cabal_chat') = (feed_item_id IS NULL)
  ),
  CONSTRAINT comments_author_shape CHECK (
    (author_kind = 'user') = (author_id IS NOT NULL)
    AND (author_kind = 'user') = (body IS NOT NULL)
    AND (author_kind = 'system') = (system_outcome IS NOT NULL)
    AND (author_kind = 'user' OR thread_kind = 'proposal')
  ),
  CONSTRAINT comments_deleted_whole CHECK (num_nonnulls(deleted_at, deleted_by, deleted_by_kind) IN (0, 3))
);

CREATE INDEX comments_thread_idx ON comments (thread_id, created_at DESC, id DESC);

CREATE INDEX comments_parent_idx ON comments (parent_id, created_at, id) WHERE parent_id IS NOT NULL;

CREATE TABLE reactions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users (id),
  feed_item_id uuid REFERENCES feed_items (id),
  comment_id uuid REFERENCES comments (id),
  emoji text NOT NULL CHECK (emoji ~ '^[a-z_]{1,32}$'),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (feed_item_id, user_id, emoji),
  UNIQUE (comment_id, user_id, emoji),
  CONSTRAINT reactions_one_target CHECK (num_nonnulls(feed_item_id, comment_id) = 1)
);

CREATE TABLE follows (
  follower_id uuid NOT NULL REFERENCES users (id),
  followee_id uuid NOT NULL REFERENCES users (id),
  source follow_source NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (follower_id, followee_id),
  CONSTRAINT follows_not_self CHECK (follower_id <> followee_id)
);

CREATE TABLE mutes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users (id),
  muted_kind feed_item_kind,
  muted_cabal_id uuid REFERENCES cabals (id),
  muted_asset_id uuid REFERENCES assets (id),
  muted_user_id uuid REFERENCES users (id),
  muted_feed_item_id uuid REFERENCES feed_items (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (
    user_id, muted_kind, muted_cabal_id, muted_asset_id, muted_user_id, muted_feed_item_id
  ),
  CONSTRAINT mutes_one_target CHECK (
    num_nonnulls(muted_kind, muted_cabal_id, muted_asset_id, muted_user_id, muted_feed_item_id) = 1
  )
);

CREATE TABLE reports (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  reporter_id uuid NOT NULL REFERENCES users (id),
  comment_id uuid REFERENCES comments (id),
  user_id uuid REFERENCES users (id),
  cabal_id uuid REFERENCES cabals (id),
  reason report_reason NOT NULL,
  note text CHECK (char_length(note) <= 500),
  status report_status NOT NULL DEFAULT 'open',
  resolution text,
  resolved_by uuid REFERENCES users (id),
  resolved_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT reports_one_target CHECK (num_nonnulls(comment_id, user_id, cabal_id) = 1),
  CONSTRAINT reports_resolved_whole CHECK (
    num_nonnulls(resolution, resolved_by, resolved_at) = CASE status WHEN 'resolved' THEN 3 ELSE 0 END
  )
);

CREATE INDEX reports_open_idx ON reports (created_at, id) WHERE status = 'open';

-- ledger

CREATE TABLE money_ops (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind op_kind NOT NULL,
  status op_status NOT NULL,
  request_key text NOT NULL UNIQUE,
  parent_id uuid,
  parent_kind op_kind GENERATED ALWAYS AS (
    CASE kind WHEN 'swap' THEN 'cash_out'::op_kind WHEN 'refund' THEN 'fund'::op_kind END
  ) STORED,
  user_id uuid REFERENCES users (id),
  cabal_id uuid REFERENCES cabals (id),
  proposal_id uuid REFERENCES proposals (id),
  side trade_side,
  asset text NOT NULL,
  amount numeric(38, 0) CHECK (amount > 0),
  units numeric(38, 0) CHECK (units > 0),
  lease_until timestamptz,
  lease_token uuid,
  detail jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(detail) = 'object'),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  settled_at timestamptz,
  UNIQUE (id, kind),
  CONSTRAINT money_ops_parent_fkey FOREIGN KEY (parent_id, parent_kind) REFERENCES money_ops (id, kind),
  CONSTRAINT money_ops_status_of_kind CHECK (
    CASE kind
      WHEN 'deposit' THEN status = 'credited'
      WHEN 'onramp' THEN status IN ('created', 'opened', 'confirmed', 'submitted', 'cancelled', 'failed', 'expired')
      WHEN 'bounce' THEN status IN ('detected', 'signing', 'submitted', 'bounced', 'failed', 'held')
      WHEN 'withdraw' THEN status IN ('authorized', 'created', 'signing', 'submitted', 'confirmed', 'failed')
      WHEN 'fund' THEN status IN (
        'created', 'signing', 'submitted', 'landed', 'settled', 'failed', 'refunding', 'refunded'
      )
      WHEN 'cash_out' THEN status IN (
        'queued', 'selling', 'paying', 'signing', 'submitted', 'completed', 'failed'
      )
      WHEN 'refund' THEN status IN ('signing', 'submitted', 'settled', 'failed')
      WHEN 'swap' THEN status IN (
        'waiting', 'blocked', 'created', 'signing', 'submitted', 'confirmed', 'failed', 'stuck'
      )
    END
  ),
  CONSTRAINT money_ops_owner_of_kind CHECK (
    CASE
      WHEN kind IN ('deposit', 'onramp', 'withdraw') THEN user_id IS NOT NULL AND cabal_id IS NULL
      WHEN kind IN ('bounce', 'swap') THEN user_id IS NULL AND cabal_id IS NOT NULL
      ELSE user_id IS NOT NULL AND cabal_id IS NOT NULL
    END
  ),
  CONSTRAINT money_ops_source_of_kind CHECK (
    CASE kind
      WHEN 'swap' THEN num_nonnulls(parent_id, proposal_id) = 1
      WHEN 'refund' THEN parent_id IS NOT NULL AND proposal_id IS NULL
      ELSE parent_id IS NULL AND proposal_id IS NULL
    END
  ),
  CONSTRAINT money_ops_side_of_kind CHECK (
    (kind = 'swap') = (side IS NOT NULL) AND (kind <> 'swap' OR parent_id IS NULL OR side = 'sell')
  ),
  CONSTRAINT money_ops_amount_of_kind CHECK (
    CASE
      WHEN kind IN ('deposit', 'withdraw', 'fund', 'refund') THEN amount IS NOT NULL AND units IS NULL
      WHEN kind = 'onramp' THEN units IS NULL
      WHEN kind = 'cash_out' THEN units IS NOT NULL
      WHEN kind = 'swap' AND side = 'buy' THEN amount IS NOT NULL AND units IS NULL
      WHEN kind = 'swap' THEN units IS NOT NULL AND amount IS NULL
      ELSE num_nonnulls(amount, units) = 1
    END
  ),
  CONSTRAINT money_ops_shares_asset CHECK (
    CASE kind WHEN 'cash_out' THEN asset = 'shares:' || cabal_id::text ELSE asset NOT LIKE 'shares:%' END
  ),
  CONSTRAINT money_ops_lease_whole CHECK ((lease_until IS NULL) = (lease_token IS NULL))
);

CREATE INDEX money_ops_live_idx ON money_ops (kind, status, updated_at);

CREATE INDEX money_ops_user_idx ON money_ops (user_id, created_at DESC);

CREATE INDEX money_ops_cabal_idx ON money_ops (cabal_id, created_at DESC);

CREATE INDEX money_ops_parent_idx ON money_ops (parent_id) WHERE parent_id IS NOT NULL;

CREATE INDEX money_ops_proposal_idx ON money_ops (proposal_id, created_at DESC) WHERE proposal_id IS NOT NULL;

CREATE UNIQUE INDEX money_ops_live_sell_key ON money_ops (parent_id, asset)
  WHERE kind = 'swap' AND status <> 'failed';

CREATE UNIQUE INDEX money_ops_one_refund_key ON money_ops (parent_id) WHERE kind = 'refund';

CREATE UNIQUE INDEX money_ops_live_cash_out_key ON money_ops (user_id, cabal_id)
  WHERE kind = 'cash_out' AND status NOT IN ('completed', 'failed');

CREATE UNIQUE INDEX money_ops_live_trade_key ON money_ops (cabal_id)
  WHERE kind = 'swap' AND parent_id IS NULL AND status IN ('created', 'signing', 'submitted', 'stuck');

CREATE UNIQUE INDEX money_ops_onramp_link_key ON money_ops ((detail ->> 'link_token_hash')) WHERE kind = 'onramp';

CREATE TABLE chain_txs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  op_id uuid,
  kind chain_kind NOT NULL,
  op_kind op_kind GENERATED ALWAYS AS (
    CASE kind
      WHEN 'fund' THEN 'fund'::op_kind
      WHEN 'withdraw' THEN 'withdraw'::op_kind
      WHEN 'payout' THEN 'cash_out'::op_kind
      WHEN 'bounce' THEN 'bounce'::op_kind
      WHEN 'refund' THEN 'refund'::op_kind
      WHEN 'swap' THEN 'swap'::op_kind
    END
  ) STORED,
  status chain_status NOT NULL DEFAULT 'signed',
  signed_tx bytea NOT NULL CHECK (octet_length(signed_tx) > 0),
  signature text NOT NULL UNIQUE,
  last_valid_block_height bigint NOT NULL CHECK (last_valid_block_height > 0),
  destination text,
  landed_slot bigint,
  deltas jsonb,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT chain_txs_op_fkey FOREIGN KEY (op_id, op_kind) REFERENCES money_ops (id, kind),
  CONSTRAINT chain_txs_topup_shape CHECK (
    (kind = 'topup') = (op_id IS NULL) AND (kind = 'topup') = (destination IS NOT NULL)
  ),
  CONSTRAINT chain_txs_landed_shape CHECK (
    num_nonnulls(landed_slot, deltas) = CASE status WHEN 'landed' THEN 2 ELSE 0 END
  ),
  CONSTRAINT chain_txs_failed_shape CHECK (
    CASE status WHEN 'failed' THEN error IS NOT NULL WHEN 'expired' THEN true ELSE error IS NULL END
  )
);

CREATE INDEX chain_txs_op_idx ON chain_txs (op_id, created_at DESC);

CREATE UNIQUE INDEX chain_txs_live_op_key ON chain_txs (op_id) WHERE status IN ('signed', 'sent', 'landed');

CREATE UNIQUE INDEX chain_txs_live_topup_key ON chain_txs (destination)
  WHERE kind = 'topup' AND status IN ('signed', 'sent');

CREATE INDEX chain_txs_topup_idx ON chain_txs (destination, created_at DESC) WHERE kind = 'topup';

CREATE TABLE ledger_txns (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  op_id uuid NOT NULL,
  kind ledger_txn_kind NOT NULL,
  op_kind op_kind NOT NULL GENERATED ALWAYS AS (
    CASE
      WHEN kind = 'deposit' THEN 'deposit'::op_kind
      WHEN kind IN ('withdraw_hold', 'withdraw_land', 'withdraw_release') THEN 'withdraw'::op_kind
      WHEN kind IN ('fund_hold', 'fund_release', 'fund_land', 'fund_mint') THEN 'fund'::op_kind
      WHEN kind = 'refund_land' THEN 'refund'::op_kind
      WHEN kind IN ('bounce_detect', 'bounce_land') THEN 'bounce'::op_kind
      WHEN kind IN ('cash_out_start', 'cash_out_pay') THEN 'cash_out'::op_kind
      WHEN kind IN ('cash_out_sell', 'cash_out_return', 'swap_reserve', 'swap_fill', 'swap_release') THEN 'swap'::op_kind
    END
  ) STORED,
  cabal_id uuid REFERENCES cabals (id),
  cabal_seq bigint CHECK (cabal_seq > 0),
  applied boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (op_id, kind),
  UNIQUE (cabal_id, cabal_seq),
  CONSTRAINT ledger_txns_op_fkey FOREIGN KEY (op_id, op_kind) REFERENCES money_ops (id, kind),
  CONSTRAINT ledger_txns_seq_on_cabals CHECK ((cabal_id IS NULL) = (cabal_seq IS NULL)),
  CONSTRAINT ledger_txns_pot_kinds_have_cabal CHECK (
    cabal_id IS NOT NULL
    OR kind IN ('deposit', 'withdraw_hold', 'withdraw_land', 'withdraw_release', 'fund_hold', 'fund_release')
  )
);

CREATE INDEX ledger_txns_kind_idx ON ledger_txns (kind, created_at);

CREATE TABLE ledger_entries (
  txn_id uuid NOT NULL REFERENCES ledger_txns (id),
  owner_kind owner_kind NOT NULL,
  owner_id uuid NOT NULL,
  account ledger_account NOT NULL,
  asset text NOT NULL,
  amount numeric(38, 0) NOT NULL CHECK (amount <> 0),
  PRIMARY KEY (txn_id, owner_kind, owner_id, account, asset),
  CONSTRAINT ledger_entries_account_of_owner CHECK (
    CASE owner_kind
      WHEN 'user' THEN account IN ('wallet', 'held', 'shares', 'external')
      WHEN 'cabal' THEN account IN ('treasury', 'venue', 'inbound', 'cashout', 'quarantine', 'issued', 'external')
    END
  ),
  CONSTRAINT ledger_entries_shares_asset CHECK (
    (account IN ('shares', 'issued')) = (asset LIKE 'shares:%')
    AND (account <> 'issued' OR asset = 'shares:' || owner_id::text)
  )
);

CREATE INDEX ledger_entries_owner_idx ON ledger_entries (owner_kind, owner_id, account, asset);

CREATE TABLE balances (
  owner_kind owner_kind NOT NULL,
  owner_id uuid NOT NULL,
  account ledger_account NOT NULL,
  asset text NOT NULL,
  amount numeric(38, 0) NOT NULL DEFAULT 0,
  user_id uuid GENERATED ALWAYS AS (CASE owner_kind WHEN 'user' THEN owner_id END) STORED REFERENCES users (id),
  cabal_id uuid GENERATED ALWAYS AS (CASE owner_kind WHEN 'cabal' THEN owner_id END) STORED REFERENCES cabals (id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (owner_kind, owner_id, account, asset),
  CONSTRAINT balances_no_overdraft CHECK (
    CASE account WHEN 'external' THEN true WHEN 'issued' THEN amount <= 0 ELSE amount >= 0 END
  )
);

CREATE INDEX balances_holders_idx ON balances (asset) WHERE account = 'shares' AND amount > 0;

CREATE FUNCTION ledger_refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'integrity_constraint_violation';
END
$$;

CREATE TRIGGER ledger_txns_append_only BEFORE DELETE OR TRUNCATE ON ledger_txns
  FOR EACH STATEMENT EXECUTE FUNCTION ledger_refuse_change();

CREATE TRIGGER ledger_entries_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON ledger_entries
  FOR EACH STATEMENT EXECUTE FUNCTION ledger_refuse_change();

CREATE FUNCTION ledger_allow_only_apply() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  -- op_kind is generated from kind, and a BEFORE trigger sees it as NULL in NEW.
  IF OLD.applied OR NOT NEW.applied
    OR to_jsonb(OLD) - '{applied,op_kind}'::text[] <> to_jsonb(NEW) - '{applied,op_kind}'::text[]
  THEN
    RAISE EXCEPTION 'ledger_txns is append-only' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF EXISTS (
    SELECT 1 FROM ledger_entries e
    WHERE e.txn_id = NEW.id AND NOT EXISTS (
      SELECT 1 FROM balances b
      WHERE b.owner_kind = e.owner_kind AND b.owner_id = e.owner_id AND b.account = e.account AND b.asset = e.asset
    )
  ) THEN
    RAISE EXCEPTION 'ledger transaction % has an entry with no balances row', NEW.id USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;

CREATE TRIGGER ledger_txns_apply_once BEFORE UPDATE ON ledger_txns
  FOR EACH ROW EXECUTE FUNCTION ledger_allow_only_apply();

CREATE FUNCTION ledger_refuse_late_entry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ledger_txns t WHERE t.id = NEW.txn_id AND t.applied) THEN
    RAISE EXCEPTION 'ledger transaction % is closed', NEW.txn_id USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END
$$;

CREATE TRIGGER ledger_entries_open_txn BEFORE INSERT ON ledger_entries
  FOR EACH ROW EXECUTE FUNCTION ledger_refuse_late_entry();

CREATE FUNCTION ledger_check_complete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM ledger_entries e WHERE e.txn_id = NEW.id) THEN
    RAISE EXCEPTION 'ledger transaction % has no entries', NEW.id USING ERRCODE = 'check_violation';
  END IF;
  IF EXISTS (SELECT 1 FROM ledger_entries e WHERE e.txn_id = NEW.id GROUP BY e.asset HAVING sum(e.amount) <> 0) THEN
    RAISE EXCEPTION 'ledger transaction % does not balance', NEW.id USING ERRCODE = 'check_violation';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM ledger_txns t WHERE t.id = NEW.id AND t.applied) THEN
    RAISE EXCEPTION 'ledger transaction % was not applied to balances', NEW.id USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER ledger_txns_complete AFTER INSERT ON ledger_txns
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ledger_check_complete();

-- notify

CREATE TABLE notifications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users (id),
  kind push_kind NOT NULL,
  source_id uuid NOT NULL,
  title text NOT NULL,
  body text NOT NULL,
  data jsonb NOT NULL DEFAULT '{}',
  status notification_status NOT NULL DEFAULT 'pending',
  sent_at timestamptz,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (source_id, user_id, kind),
  CONSTRAINT notifications_sent_shape CHECK ((status = 'sent') = (sent_at IS NOT NULL)),
  CONSTRAINT notifications_failed_shape CHECK (status <> 'failed' OR error IS NOT NULL)
);

-- platform

CREATE TABLE events (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  type text NOT NULL,
  version int NOT NULL CHECK (version > 0),
  subject text NOT NULL,
  payload jsonb NOT NULL,
  actor_kind actor_kind NOT NULL,
  actor_id uuid,
  occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  published_at timestamptz,
  CONSTRAINT events_actor_shape CHECK ((actor_kind = 'system') = (actor_id IS NULL))
);

CREATE INDEX events_unpublished_idx ON events (occurred_at, id) WHERE published_at IS NULL;

CREATE INDEX events_published_idx ON events (published_at) WHERE published_at IS NOT NULL;

CREATE TABLE event_deliveries (
  consumer text NOT NULL,
  event_id uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  status delivery_status NOT NULL DEFAULT 'done',
  attempts int NOT NULL DEFAULT 1 CHECK (attempts > 0),
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  dead_at timestamptz,
  PRIMARY KEY (consumer, event_id),
  CONSTRAINT event_deliveries_dead_shape CHECK (
    num_nonnulls(error, dead_at) = CASE status WHEN 'done' THEN 0 ELSE 2 END
  )
);

CREATE INDEX event_deliveries_event_idx ON event_deliveries (event_id);

CREATE INDEX event_deliveries_dead_idx ON event_deliveries (dead_at) WHERE status = 'dead';

CREATE TABLE idempotency_keys (
  user_id uuid NOT NULL REFERENCES users (id),
  key text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 200),
  request_hash bytea NOT NULL,
  status idempotency_status NOT NULL DEFAULT 'claimed',
  claimed_until timestamptz NOT NULL,
  response_status int,
  response_body bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, key),
  CONSTRAINT idempotency_keys_reply_shape CHECK (
    num_nonnulls(response_status, response_body) = CASE status WHEN 'completed' THEN 2 ELSE 0 END
  )
);

CREATE INDEX idempotency_keys_created_idx ON idempotency_keys (created_at);

CREATE TABLE relayer_sponsor_reservations (
  ref uuid NOT NULL,
  scope sponsor_scope NOT NULL,
  scope_key text NOT NULL,
  lamports bigint NOT NULL CHECK (lamports > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  released_at timestamptz,
  PRIMARY KEY (ref, scope)
);

CREATE INDEX relayer_sponsor_reservations_budget_idx
  ON relayer_sponsor_reservations (scope, scope_key, created_at) WHERE released_at IS NULL;

-- ops

CREATE TABLE admin_actions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id uuid NOT NULL UNIQUE,
  actor_id uuid NOT NULL REFERENCES users (id),
  action admin_action_kind NOT NULL,
  target_type admin_target_kind NOT NULL,
  target_id text NOT NULL,
  reason text NOT NULL CHECK (reason <> ''),
  before jsonb,
  after jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX admin_actions_newest_idx ON admin_actions (created_at DESC, id DESC);

CREATE TABLE ops_settings (
  name ops_setting_name PRIMARY KEY,
  value jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  updated_by uuid REFERENCES users (id)
);

-- ranking

CREATE MATERIALIZED VIEW leaderboard AS
WITH ranges AS (
  SELECT '1H'::leaderboard_range AS range, now() - interval '1 hour' AS since
  UNION ALL SELECT '1D'::leaderboard_range, now() - interval '1 day'
  UNION ALL SELECT '1W'::leaderboard_range, now() - interval '7 days'
  UNION ALL SELECT '1M'::leaderboard_range, now() - interval '1 month'
  UNION ALL SELECT 'ALL'::leaderboard_range, '-infinity'::timestamptz
),
windows AS (
  SELECT
    pot.owner_id AS cabal_id, ranges.range,
    first.cabal_seq AS start_seq, first.value AS start_value, first.total_shares AS start_total,
    last.cabal_seq AS end_seq, last.value AS end_value, last.total_shares AS end_total
  FROM balances pot
  CROSS JOIN ranges
  CROSS JOIN LATERAL (
    SELECT p.value, p.total_shares, p.cabal_seq FROM value_points p
    WHERE p.subject_kind = 'cabal' AND p.subject_id = pot.owner_id
    ORDER BY p.ts DESC LIMIT 1
  ) last
  CROSS JOIN LATERAL (
    SELECT p.value, p.total_shares, p.cabal_seq FROM value_points p
    WHERE p.subject_kind = 'cabal' AND p.subject_id = pot.owner_id AND p.ts >= coalesce((
      SELECT max(b.ts) FROM value_points b
      WHERE b.subject_kind = 'cabal' AND b.subject_id = pot.owner_id AND b.ts <= ranges.since
    ), '-infinity')
    ORDER BY p.ts LIMIT 1
  ) first
  WHERE pot.account = 'issued'
),
share_moves AS (
  SELECT t.cabal_id, e.owner_id AS user_id, t.cabal_seq, e.amount
  FROM ledger_entries e JOIN ledger_txns t ON t.id = e.txn_id
  WHERE e.account = 'shares'
),
flows AS NOT MATERIALIZED (
  SELECT t.cabal_id, member.owner_id AS user_id, t.cabal_seq, pot.amount AS paid_in, 0::numeric AS paid_out
  FROM ledger_txns t
  JOIN ledger_entries member ON member.txn_id = t.id AND member.account = 'shares'
  JOIN ledger_entries pot ON pot.txn_id = t.id AND pot.account = 'treasury'
  WHERE t.kind = 'fund_mint'
  UNION ALL
  SELECT left_pot.cabal_id, member.owner_id, left_pot.cabal_seq, 0::numeric, member.amount
  FROM ledger_txns paid
  JOIN ledger_txns left_pot ON left_pot.op_id = paid.op_id AND left_pot.kind = 'cash_out_start'
  JOIN ledger_entries member ON member.txn_id = paid.id AND member.account = 'wallet'
  WHERE paid.kind = 'cash_out_pay'
),
cabal_rows AS (
  SELECT
    w.cabal_id, w.range, w.start_value, w.end_value,
    coalesce(sum(f.paid_in), 0) AS paid_in, coalesce(sum(f.paid_out), 0) AS paid_out
  FROM windows w
  LEFT JOIN flows f ON f.cabal_id = w.cabal_id AND f.cabal_seq > w.start_seq AND f.cabal_seq <= w.end_seq
  GROUP BY w.cabal_id, w.range, w.start_value, w.end_value
),
member_rows AS (
  SELECT
    w.cabal_id, held.user_id, w.range,
    CASE WHEN w.start_total > 0 THEN div(w.start_value * held.start_shares, w.start_total) ELSE 0 END AS start_value,
    CASE WHEN w.end_total > 0 THEN div(w.end_value * held.end_shares, w.end_total) ELSE 0 END AS end_value,
    moved.paid_in, moved.paid_out
  FROM windows w
  CROSS JOIN LATERAL (
    SELECT
      s.user_id,
      coalesce(sum(s.amount) FILTER (WHERE s.cabal_seq <= w.start_seq), 0) AS start_shares,
      coalesce(sum(s.amount) FILTER (WHERE s.cabal_seq <= w.end_seq), 0) AS end_shares
    FROM share_moves s WHERE s.cabal_id = w.cabal_id
    GROUP BY s.user_id
  ) held
  CROSS JOIN LATERAL (
    SELECT coalesce(sum(f.paid_in), 0) AS paid_in, coalesce(sum(f.paid_out), 0) AS paid_out
    FROM flows f
    WHERE f.cabal_id = w.cabal_id AND f.user_id = held.user_id
      AND f.cabal_seq > w.start_seq AND f.cabal_seq <= w.end_seq
  ) moved
),
scored AS (
  SELECT
    'cabal'::leaderboard_subject AS subject_kind, cabal_id AS subject_id, cabal_id, range,
    end_value AS value, end_value - start_value - paid_in + paid_out AS gain, start_value + paid_in AS base
  FROM cabal_rows
  UNION ALL
  SELECT
    'member'::leaderboard_subject, user_id, cabal_id, range,
    end_value, end_value - start_value - paid_in + paid_out, start_value + paid_in
  FROM member_rows
  UNION ALL
  SELECT
    'person'::leaderboard_subject, user_id, '00000000-0000-0000-0000-000000000000'::uuid, range,
    sum(end_value), sum(end_value - start_value - paid_in + paid_out), sum(start_value + paid_in)
  FROM member_rows GROUP BY user_id, range
)
SELECT
  subject_kind, subject_id, cabal_id, range,
  value::numeric(38, 0) AS value,
  gain::numeric(38, 0) AS gain,
  base::numeric(38, 0) AS base,
  CASE WHEN base >= 10000 THEN floor(gain * 10000 / base)::bigint END AS return_bps
FROM scored;

CREATE UNIQUE INDEX leaderboard_subject_key ON leaderboard (subject_kind, subject_id, cabal_id, range);

CREATE INDEX leaderboard_rank_idx
  ON leaderboard (subject_kind, range, cabal_id, return_bps DESC NULLS LAST, gain DESC, subject_id);
