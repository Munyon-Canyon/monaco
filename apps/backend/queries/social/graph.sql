-- name: LockPair :exec
SELECT pg_advisory_xact_lock(hashtextextended(
  'follow:' || least(@user_a::uuid, @user_b::uuid)::text || ':' || greatest(@user_a::uuid, @user_b::uuid)::text, 0
));

-- name: InsertFollow :execrows
INSERT INTO follows (follower_id, followee_id, source) VALUES (@follower_id, @followee_id, @source)
ON CONFLICT DO NOTHING;

-- name: DeleteFollow :execrows
DELETE FROM follows WHERE follower_id = @follower_id AND followee_id = @followee_id;

-- name: DeleteFollowsBetween :many
DELETE FROM follows
WHERE (follower_id = @user_a AND followee_id = @user_b) OR (follower_id = @user_b AND followee_id = @user_a)
RETURNING follower_id, followee_id;

-- name: ListFollowing :many
SELECT followee_id FROM follows WHERE follower_id = @follower_id ORDER BY followee_id;

-- name: InsertMute :execrows
INSERT INTO mutes (user_id, muted_kind, muted_cabal_id, muted_asset_id, muted_user_id, muted_feed_item_id)
VALUES (@user_id, @muted_kind, @muted_cabal_id, @muted_asset_id, @muted_user_id, @muted_feed_item_id)
ON CONFLICT DO NOTHING;

-- name: DeleteMute :execrows
DELETE FROM mutes
WHERE user_id = @user_id AND (
  muted_kind = sqlc.narg(muted_kind) OR muted_cabal_id = sqlc.narg(muted_cabal_id)
  OR muted_asset_id = sqlc.narg(muted_asset_id) OR muted_user_id = sqlc.narg(muted_user_id)
  OR muted_feed_item_id = sqlc.narg(muted_feed_item_id)
);
