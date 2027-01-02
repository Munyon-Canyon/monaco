-- name: InsertReaction :execrows
INSERT INTO reactions (user_id, feed_item_id, comment_id, emoji)
VALUES (@user_id, @feed_item_id, @comment_id, @emoji)
ON CONFLICT DO NOTHING;

-- name: DeleteReaction :execrows
DELETE FROM reactions
WHERE user_id = @user_id AND emoji = @emoji
  AND (feed_item_id = sqlc.narg(feed_item_id) OR comment_id = sqlc.narg(comment_id));

-- name: CountFeedItemReactions :many
SELECT feed_item_id::uuid AS feed_item_id, emoji, count(*) AS total, bool_or(user_id = @viewer_id)::bool AS is_mine
FROM reactions WHERE feed_item_id = ANY(@feed_item_ids::uuid[]) GROUP BY feed_item_id, emoji
ORDER BY feed_item_id, emoji;

-- name: CountCommentReactions :many
SELECT comment_id::uuid AS comment_id, emoji, count(*) AS total, bool_or(user_id = @viewer_id)::bool AS is_mine
FROM reactions WHERE comment_id = ANY(@comment_ids::uuid[]) GROUP BY comment_id, emoji
ORDER BY comment_id, emoji;
