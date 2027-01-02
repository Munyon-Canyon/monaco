-- name: InsertComment :one
INSERT INTO comments (
  thread_kind, cabal_id, feed_item_id, parent_id, author_id, reply_to_user_id, mentioned_user_ids, body
) VALUES (
  @thread_kind, @cabal_id, @feed_item_id, @parent_id, @author_id::uuid, @reply_to_user_id, @mentioned_user_ids, @body::text
)
RETURNING id, created_at;

-- name: InsertSystemReply :execrows
INSERT INTO comments (thread_kind, cabal_id, feed_item_id, author_kind, system_outcome)
VALUES ('proposal', @cabal_id::uuid, @feed_item_id::uuid, 'system', @system_outcome::system_outcome)
ON CONFLICT (feed_item_id, system_outcome) DO NOTHING;

-- name: GetComment :one
SELECT * FROM comments WHERE id = @id;

-- name: ListThread :many
SELECT * FROM comments
WHERE thread_id = @thread_id AND (created_at, id) < (@before_created_at::timestamptz, @before_id::uuid)
  AND (author_id IS NULL OR NOT author_id = ANY(@hidden_user_ids::uuid[]))
ORDER BY created_at DESC, id DESC LIMIT @max_rows;

-- name: CountUnread :one
SELECT count(*) FROM comments
WHERE thread_id = @cabal_id AND deleted_at IS NULL AND author_id <> @viewer_id::uuid
  AND NOT author_id = ANY(@hidden_user_ids::uuid[])
  AND created_at > coalesce(sqlc.narg(last_seen_at)::timestamptz, '-infinity');

-- name: SoftDeleteComment :execrows
UPDATE comments SET deleted_at = now(), deleted_by = @deleted_by::uuid, deleted_by_kind = @deleted_by_kind::comment_deleter
WHERE id = @id AND deleted_at IS NULL AND author_kind = 'user';

-- name: CountReplies :many
SELECT thread_id, count(*) AS total FROM comments
WHERE thread_id = ANY(@feed_item_ids::uuid[]) AND deleted_at IS NULL AND author_kind = 'user'
  AND NOT author_id = ANY(@hidden_user_ids::uuid[])
GROUP BY thread_id;
