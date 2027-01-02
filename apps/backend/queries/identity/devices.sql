-- name: UpsertDevice :exec
INSERT INTO device_tokens (token, user_id, environment) VALUES (@token, @user_id, @environment)
ON CONFLICT (token) DO UPDATE
SET user_id = excluded.user_id, environment = excluded.environment, last_seen_at = now();

-- name: DeleteDevice :execrows
DELETE FROM device_tokens WHERE token = @token;

-- name: DeleteOwnDevice :execrows
DELETE FROM device_tokens WHERE token = @token AND user_id = @user_id;

-- name: DeleteUserDevices :execrows
DELETE FROM device_tokens WHERE user_id = @user_id;

-- name: ListDevices :many
SELECT token, user_id, environment FROM device_tokens WHERE user_id = ANY(@user_ids::uuid[]);
