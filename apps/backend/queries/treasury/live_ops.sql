-- name: CountLiveOps :one
SELECT count(*) AS total, count(cabal_id) AS with_a_pot FROM money_ops
WHERE user_id = @user_id::uuid AND settled_at IS NULL AND status <> 'authorized';

-- name: ListLiveOpsOfCabal :many
SELECT id, kind FROM money_ops
WHERE cabal_id = @cabal_id::uuid AND settled_at IS NULL AND kind IN ('fund', 'refund', 'cash_out') ORDER BY created_at, id;
