-- name: InsertNotifications :execrows
INSERT INTO notifications (user_id, kind, source_id, title, body, data)
SELECT unnest(@user_ids::uuid[]), @kind, @source_id, @title, @body, @data
ON CONFLICT (source_id, user_id, kind) DO NOTHING;

-- name: ListPendingNotifications :many
SELECT * FROM notifications WHERE source_id = @source_id AND status = 'pending' ORDER BY id;

-- name: MarkNotificationSent :execrows
UPDATE notifications SET status = 'sent', sent_at = now(), error = NULL WHERE id = @id AND status = 'pending';

-- name: MarkNotificationFailed :execrows
UPDATE notifications SET status = 'failed', error = @error::text WHERE id = @id AND status = 'pending';
