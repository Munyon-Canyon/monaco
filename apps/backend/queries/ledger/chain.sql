-- name: SaveSigned :one
WITH op AS (
  UPDATE money_ops
  SET status = 'submitted', lease_until = NULL, lease_token = NULL, updated_at = now()
  WHERE money_ops.id = @op_id AND money_ops.status = 'signing' AND money_ops.lease_token = @lease_token::uuid
  RETURNING money_ops.id
)
INSERT INTO chain_txs (id, op_id, kind, signed_tx, signature, last_valid_block_height)
SELECT
  coalesce(sqlc.narg(id)::uuid, gen_random_uuid()), op.id, @kind::chain_kind, @signed_tx::bytea, @signature::text,
  @last_valid_block_height::bigint
FROM op
RETURNING id;

-- name: SaveSignedTopUp :one
INSERT INTO chain_txs (id, kind, signed_tx, signature, last_valid_block_height, destination)
VALUES (
  coalesce(sqlc.narg(id)::uuid, gen_random_uuid()), 'topup', @signed_tx, @signature, @last_valid_block_height,
  @destination::text
)
RETURNING id;

-- name: GetLatestChainTx :one
SELECT * FROM chain_txs WHERE op_id = @op_id::uuid ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: ListLiveTopUps :many
SELECT * FROM chain_txs WHERE kind = 'topup' AND status IN ('signed', 'sent') ORDER BY created_at, id;

-- name: CountTopUps :one
SELECT count(*) FROM chain_txs
WHERE kind = 'topup' AND destination = @destination::text AND created_at > @created_after;

-- name: GetChainTxBySignature :one
SELECT * FROM chain_txs WHERE signature = @signature;

-- name: CountChainAttempts :one
SELECT count(*) FROM chain_txs WHERE op_id = @op_id::uuid;

-- name: MarkChain :execrows
UPDATE chain_txs
SET
  status = @to_status, landed_slot = sqlc.narg(landed_slot), deltas = sqlc.narg(deltas), error = sqlc.narg(error),
  updated_at = now()
WHERE id = @id AND status = @from_status;
