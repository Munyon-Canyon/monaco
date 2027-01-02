-- name: UpsertFeedItem :one
INSERT INTO feed_items (kind, ref_kind, ref_id, cabal_id, actor_id, asset_id, payload, hidden_at)
VALUES (@kind, @ref_kind, @ref_id, @cabal_id, @actor_id, @asset_id, @payload, CASE WHEN @is_hidden::bool THEN now() END)
ON CONFLICT (ref_id, ref_kind, kind) DO UPDATE
SET
  actor_id = coalesce(feed_items.actor_id, excluded.actor_id),
  asset_id = coalesce(feed_items.asset_id, excluded.asset_id),
  payload = feed_items.payload || excluded.payload,
  updated_at = now()
RETURNING id, actor_id;

-- name: GetFeedItem :one
SELECT * FROM feed_items WHERE id = @id AND hidden_at IS NULL AND (kind <> 'proposal' OR actor_id IS NOT NULL);

-- name: HideCabalFeedItems :execrows
UPDATE feed_items SET hidden_at = now() WHERE cabal_id = @cabal_id::uuid AND hidden_at IS NULL;

-- name: ListFeed :many
SELECT f.* FROM feed_items f
WHERE f.hidden_at IS NULL AND (f.kind <> 'proposal' OR f.actor_id IS NOT NULL)
  AND (f.created_at, f.id) < (@before_created_at::timestamptz, @before_id::uuid)
  AND (NOT @only_following::bool OR EXISTS (
    SELECT 1 FROM follows w WHERE w.follower_id = @viewer_id AND w.followee_id = f.actor_id
  ))
  AND (f.actor_id IS NULL OR NOT f.actor_id = ANY(@hidden_user_ids::uuid[]))
  AND NOT EXISTS (
    SELECT 1 FROM mutes m
    WHERE m.user_id = @viewer_id AND (
      m.muted_kind = f.kind OR m.muted_cabal_id = f.cabal_id OR m.muted_asset_id = f.asset_id
      OR m.muted_user_id = f.actor_id OR m.muted_feed_item_id = f.id
    )
  )
ORDER BY f.created_at DESC, f.id DESC LIMIT @max_rows;
