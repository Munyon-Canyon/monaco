-- name: InsertUser :one
INSERT INTO users (privy_user_id) VALUES (@privy_user_id)
ON CONFLICT (privy_user_id) DO NOTHING
RETURNING id;

-- name: GetUserByPrivyID :one
SELECT id, handle, display_name, photo_key, is_admin, banned_at, deleted_at, created_at
FROM users WHERE privy_user_id = @privy_user_id;

-- name: ListUsers :many
SELECT id, handle, display_name, photo_key, is_admin, banned_at, deleted_at, created_at
FROM users WHERE id = ANY(@ids::uuid[]);

-- name: ListUnlistedUsers :many
SELECT id FROM users WHERE banned_at IS NOT NULL OR deleted_at IS NOT NULL;

-- name: GetUserByHandle :one
SELECT id, handle, display_name, photo_key, is_admin, banned_at, deleted_at, created_at
FROM users WHERE handle = @handle::text;

-- name: LockUserRow :one
SELECT id, banned_at, deleted_at FROM users WHERE id = @id FOR UPDATE;

-- name: SetHandle :execrows
UPDATE users SET handle = @handle::text, updated_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: SetDisplayName :execrows
UPDATE users SET display_name = @display_name, updated_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: SetPhotoKey :execrows
UPDATE users SET photo_key = @photo_key, updated_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: TombstoneUser :execrows
UPDATE users
SET deleted_at = now(), handle = NULL, display_name = '', photo_key = NULL, is_admin = false, updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: BanUser :execrows
UPDATE users SET banned_at = now(), updated_at = now() WHERE id = @id AND banned_at IS NULL AND deleted_at IS NULL;

-- name: UnbanUser :execrows
UPDATE users SET banned_at = NULL, updated_at = now() WHERE id = @id AND banned_at IS NOT NULL;

-- name: SetAdmin :execrows
UPDATE users SET is_admin = @is_admin, updated_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: HasAdmin :one
SELECT EXISTS (SELECT FROM users WHERE is_admin);

-- name: SetPushOff :execrows
UPDATE users SET push_off = @kinds::text[]::push_kind[], updated_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: ListPushOff :many
SELECT id, push_off::text[] AS push_off FROM users WHERE id = ANY(@ids::uuid[]);

-- name: GetMe :one
SELECT u.id, u.handle, u.display_name, u.photo_key, w.address
FROM users u JOIN wallets w ON w.user_id = u.id WHERE u.id = @id AND u.deleted_at IS NULL;
