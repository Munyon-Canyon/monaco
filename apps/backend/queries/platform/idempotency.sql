-- name: ClaimIdempotencyKey :execrows
INSERT INTO idempotency_keys (user_id, key, request_hash, claimed_until)
VALUES (@user_id, @key, @request_hash, @claimed_until)
ON CONFLICT (user_id, key) DO NOTHING;

-- name: GetIdempotencyKey :one
SELECT * FROM idempotency_keys WHERE user_id = @user_id AND key = @key;

-- name: TakeOverIdempotencyKey :execrows
UPDATE idempotency_keys SET claimed_until = @claimed_until
WHERE user_id = @user_id AND key = @key AND status = 'claimed' AND claimed_until = @lapsed_claim;

-- name: CompleteIdempotencyKey :execrows
UPDATE idempotency_keys
SET status = 'completed', response_status = @response_status::int, response_body = coalesce(@response_body::bytea, '')
WHERE user_id = @user_id AND key = @key AND status = 'claimed' AND claimed_until = @claimed_until;

-- name: ReleaseIdempotencyKey :execrows
DELETE FROM idempotency_keys
WHERE user_id = @user_id AND key = @key AND status = 'claimed' AND claimed_until = @claimed_until;

-- name: SweepIdempotencyKeys :execrows
DELETE FROM idempotency_keys WHERE created_at < @created_before;
