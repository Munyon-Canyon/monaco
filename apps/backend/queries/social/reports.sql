-- name: InsertReport :one
INSERT INTO reports (reporter_id, comment_id, user_id, cabal_id, reason, note)
VALUES (@reporter_id, @comment_id, @user_id, @cabal_id, @reason, @note)
RETURNING id;

-- name: GetReport :one
SELECT * FROM reports WHERE id = @id;

-- name: ListOpenReports :many
SELECT sqlc.embed(r), c.body AS comment_body FROM reports r
LEFT JOIN comments c ON c.id = r.comment_id
WHERE r.status = 'open' AND (r.created_at, r.id) > (@after_created_at::timestamptz, @after_id::uuid)
ORDER BY r.created_at, r.id LIMIT @max_rows;

-- name: ResolveReport :execrows
UPDATE reports
SET status = 'resolved', resolution = @resolution::text, resolved_by = @resolved_by::uuid, resolved_at = now()
WHERE id = @id AND status = 'open';

-- name: CountOpenReports :one
SELECT count(*) FROM reports WHERE status = 'open';
