-- name: InsertReport :one
INSERT INTO reports (reporter_id, comment_id, user_id, cabal_id, reason, note)
VALUES (@reporter_id, @comment_id, @user_id, @cabal_id, @reason, @note)
RETURNING id;

-- name: GetReport :one
SELECT * FROM reports WHERE id = @id;

-- name: ListOpenReports :many
SELECT * FROM reports
WHERE status = 'open' AND (created_at, id) > (@after_created_at::timestamptz, @after_id::uuid)
ORDER BY created_at, id LIMIT @max_rows;

-- name: ResolveReport :execrows
UPDATE reports
SET status = 'resolved', resolution = @resolution::text, resolved_by = @resolved_by::uuid, resolved_at = now()
WHERE id = @id AND status = 'open';
