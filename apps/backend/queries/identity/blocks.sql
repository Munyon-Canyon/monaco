-- name: InsertBlock :execrows
INSERT INTO user_blocks (blocker_id, blocked_id) VALUES (@blocker_id, @blocked_id) ON CONFLICT DO NOTHING;

-- name: DeleteBlock :execrows
DELETE FROM user_blocks WHERE blocker_id = @blocker_id AND blocked_id = @blocked_id;

-- name: IsBlockedEither :one
SELECT EXISTS (
  SELECT 1 FROM user_blocks
  WHERE (blocker_id = @user_a AND blocked_id = @user_b) OR (blocker_id = @user_b AND blocked_id = @user_a)
);

-- name: ListBlockedEither :many
SELECT DISTINCT (CASE WHEN blocker_id = @user_id THEN blocked_id ELSE blocker_id END)::uuid AS user_id
FROM user_blocks WHERE blocker_id = @user_id OR blocked_id = @user_id;
