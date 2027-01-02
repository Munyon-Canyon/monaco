-- name: LockCabal :exec
SELECT pg_advisory_xact_lock(hashtextextended('cabal:' || @cabal_id::uuid::text, 0));

-- name: LockUser :exec
SELECT pg_advisory_xact_lock(hashtextextended('user:' || @user_id::uuid::text, 0));

-- name: InsertOp :one
INSERT INTO money_ops (
  kind, status, request_key, parent_id, user_id, cabal_id, proposal_id, side, asset, amount, units, detail
) VALUES (
  @kind, @status, @request_key, @parent_id, @user_id, @cabal_id, @proposal_id, @side, @asset, @amount, @units, @detail
)
ON CONFLICT (request_key) DO NOTHING
RETURNING *;

-- name: GetOp :one
SELECT * FROM money_ops WHERE id = @id;

-- name: GetOpByRequestKey :one
SELECT * FROM money_ops WHERE request_key = @request_key;

-- name: GetOnrampByLinkToken :one
SELECT * FROM money_ops WHERE kind = 'onramp' AND detail ->> 'link_token_hash' = @link_token_hash::text;

-- name: ListLiveOps :many
SELECT * FROM money_ops
WHERE kind = @kind AND status = ANY(@statuses::text[]::op_status[]) ORDER BY updated_at, id LIMIT @max_rows;

-- name: ListChildOps :many
SELECT * FROM money_ops WHERE parent_id = @parent_id::uuid ORDER BY created_at, id;

-- name: GetLatestProposalSwap :one
SELECT * FROM money_ops WHERE proposal_id = @proposal_id::uuid ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: HasLiveTrade :one
SELECT EXISTS (
  SELECT 1 FROM money_ops
  WHERE cabal_id = @cabal_id::uuid AND kind = 'swap' AND parent_id IS NULL
    AND status IN ('created', 'signing', 'submitted', 'stuck')
);

-- name: MoveOp :execrows
UPDATE money_ops
SET
  status = @to_status,
  detail = detail || coalesce(sqlc.narg(detail_patch)::jsonb, '{}'),
  settled_at = coalesce(sqlc.narg(settled_at), settled_at),
  lease_until = NULL,
  lease_token = NULL,
  updated_at = now()
WHERE id = @id AND status = @from_status;

-- name: LeaseOp :one
UPDATE money_ops
SET
  status = 'signing', lease_until = @lease_until::timestamptz, lease_token = gen_random_uuid(), settled_at = NULL,
  updated_at = now()
WHERE id = @id AND status = @from_status
  AND (status <> 'signing' OR lease_until IS NULL OR lease_until <= now())
RETURNING lease_token::uuid;
