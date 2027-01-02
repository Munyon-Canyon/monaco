-- name: InsertUserWallet :execrows
INSERT INTO wallets (owner_kind, user_id, privy_wallet_id, address)
VALUES ('user', @user_id::uuid, @privy_wallet_id, @address)
ON CONFLICT (user_id) DO NOTHING;

-- name: InsertPotWallet :exec
INSERT INTO wallets (owner_kind, cabal_id, privy_wallet_id, address)
VALUES ('cabal', @cabal_id::uuid, @privy_wallet_id, @address);

-- name: GetUserWallet :one
SELECT * FROM wallets WHERE user_id = @user_id::uuid;

-- name: GetPotWallet :one
SELECT * FROM wallets WHERE cabal_id = @cabal_id::uuid;

-- name: GetWalletByAddress :one
SELECT * FROM wallets WHERE address = @address;

-- name: ListWallets :many
SELECT * FROM wallets WHERE owner_kind = @owner_kind AND id > @after_id ORDER BY id LIMIT @max_rows;

-- name: AdvanceWalletCursor :execrows
UPDATE wallets
SET cursors = cursors || jsonb_build_object(@token_account::text, @signature::text)
WHERE id = @id AND cursors ->> @token_account::text IS NOT DISTINCT FROM sqlc.narg(previous_signature)::text;
