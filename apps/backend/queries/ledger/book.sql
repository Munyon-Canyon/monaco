-- name: InsertTxn :one
INSERT INTO ledger_txns (op_id, kind, cabal_id, cabal_seq)
SELECT
  o.id, @kind::ledger_txn_kind, sqlc.narg(cabal_id)::uuid,
  CASE WHEN sqlc.narg(cabal_id)::uuid IS NOT NULL THEN (
    SELECT coalesce(max(t.cabal_seq), 0) + 1 FROM ledger_txns t WHERE t.cabal_id = sqlc.narg(cabal_id)::uuid
  ) END
FROM money_ops o
WHERE o.id = @op_id AND (sqlc.narg(cabal_id)::uuid IS NULL OR o.cabal_id = sqlc.narg(cabal_id)::uuid)
RETURNING id;

-- name: InsertEntries :exec
INSERT INTO ledger_entries (txn_id, owner_kind, owner_id, account, asset, amount)
SELECT
  @txn_id, unnest(@owner_kinds::text[])::owner_kind, unnest(@owner_ids::uuid[]),
  unnest(@accounts::text[])::ledger_account, unnest(@assets::text[]), unnest(@amounts::numeric[]);

-- name: EnsureBalances :exec
INSERT INTO balances (owner_kind, owner_id, account, asset)
SELECT e.owner_kind, e.owner_id, e.account, e.asset FROM ledger_entries e WHERE e.txn_id = @txn_id
ORDER BY e.owner_kind, e.owner_id, e.account, e.asset
ON CONFLICT DO NOTHING;

-- name: ApplyEntriesToBalances :execrows
WITH claimed AS (
  UPDATE ledger_txns t SET applied = true WHERE t.id = @txn_id AND NOT t.applied RETURNING t.id
)
UPDATE balances b SET amount = b.amount + e.amount, updated_at = now()
FROM claimed JOIN ledger_entries e ON e.txn_id = claimed.id
WHERE b.owner_kind = e.owner_kind AND b.owner_id = e.owner_id
  AND b.account = e.account AND b.asset = e.asset;

-- name: GetBalance :one
SELECT coalesce((
  SELECT amount FROM balances
  WHERE owner_kind = @owner_kind AND owner_id = @owner_id AND account = @account AND asset = @asset
), 0)::numeric AS amount;

-- name: ListBalances :many
SELECT account, asset, amount FROM balances
WHERE owner_kind = @owner_kind AND owner_id = @owner_id AND amount <> 0 ORDER BY account, asset;

-- name: ListShareHolders :many
SELECT owner_id AS user_id, amount AS shares FROM balances
WHERE asset = 'shares:' || @cabal_id::uuid::text AND account = 'shares' AND amount > 0 ORDER BY owner_id;

-- name: GetOpBalance :one
SELECT coalesce(sum(e.amount), 0)::numeric AS amount
FROM money_ops o
JOIN ledger_txns t ON t.op_id = o.id
JOIN ledger_entries e ON e.txn_id = t.id
WHERE (o.id = @op_id OR o.parent_id = @op_id) AND e.account = @account AND e.asset = @asset;

-- name: GetCabalSeq :one
SELECT coalesce(max(cabal_seq), 0)::bigint FROM ledger_txns WHERE cabal_id = @cabal_id::uuid;

-- name: ListCabalActivity :many
SELECT
  t.id, t.op_id, t.kind, t.cabal_seq::bigint AS cabal_seq, t.created_at,
  o.user_id, o.proposal_id, o.side, o.asset, o.amount, o.units
FROM ledger_txns t JOIN money_ops o ON o.id = t.op_id
WHERE t.cabal_id = @cabal_id::uuid AND t.cabal_seq < @before_seq::bigint
ORDER BY t.cabal_seq DESC LIMIT @max_rows;

-- name: NetCabalFlows :one
SELECT
  coalesce(sum(e.amount) FILTER (WHERE t.kind = 'fund_mint' AND e.account = 'treasury'), 0)::numeric AS paid_in,
  coalesce(sum(e.amount) FILTER (WHERE t.kind = 'cash_out_pay' AND e.account = 'wallet'), 0)::numeric AS paid_out
FROM ledger_txns t JOIN ledger_entries e ON e.txn_id = t.id JOIN money_ops o ON o.id = t.op_id
WHERE t.cabal_id = @cabal_id::uuid AND t.kind IN ('fund_mint', 'cash_out_pay')
  AND (sqlc.narg(user_id)::uuid IS NULL OR o.user_id = sqlc.narg(user_id)::uuid)
  AND t.created_at > @from_at AND t.created_at <= @to_at;
