-- name: InsertAdminAction :execrows
INSERT INTO admin_actions (event_id, actor_id, action, target_type, target_id, reason, before, after, created_at)
VALUES (@event_id, @actor_id, @action, @target_type, @target_id, @reason, @before, @after, @created_at)
ON CONFLICT (event_id) DO NOTHING;

-- name: ListAdminActions :many
SELECT * FROM admin_actions
WHERE (created_at, id) < (@before_created_at::timestamptz, @before_id::uuid)
ORDER BY created_at DESC, id DESC LIMIT @max_rows;

-- name: GetSetting :one
SELECT * FROM ops_settings WHERE name = @name;

-- name: UpsertSetting :exec
INSERT INTO ops_settings (name, value, updated_by) VALUES (@name, @value, @updated_by)
ON CONFLICT (name) DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by, updated_at = now();
