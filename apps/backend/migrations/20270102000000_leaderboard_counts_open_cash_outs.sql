DROP MATERIALIZED VIEW leaderboard;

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
  UNION ALL
  SELECT left_pot.cabal_id, member.owner_id, left_pot.cabal_seq, 0::numeric,
    div(priced.value * leaving.shares, priced.total_shares)
  FROM ledger_txns left_pot
  JOIN money_ops o ON o.id = left_pot.op_id AND o.status NOT IN ('completed', 'failed')
  JOIN ledger_entries member ON member.txn_id = left_pot.id AND member.account = 'shares'
  CROSS JOIN LATERAL (
    SELECT -member.amount - coalesce(sum(back.amount), 0) AS shares
    FROM money_ops sale
    JOIN ledger_txns returned ON returned.op_id = sale.id AND returned.kind = 'cash_out_return'
    JOIN ledger_entries back ON back.txn_id = returned.id AND back.account = 'shares'
    WHERE sale.parent_id = left_pot.op_id
  ) leaving
  CROSS JOIN LATERAL (
    SELECT p.value, p.total_shares FROM value_points p
    WHERE p.subject_kind = 'cabal' AND p.subject_id = left_pot.cabal_id
      AND p.cabal_seq < left_pot.cabal_seq AND p.total_shares > 0
    ORDER BY p.ts DESC LIMIT 1
  ) priced
  WHERE left_pot.kind = 'cash_out_start' AND leaving.shares > 0
    AND NOT EXISTS (SELECT 1 FROM ledger_txns t WHERE t.op_id = left_pot.op_id AND t.kind = 'cash_out_pay')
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
