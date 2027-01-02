-- name: LockSponsorScope :exec
SELECT pg_advisory_xact_lock(hashtextextended('sponsor:' || @scope::sponsor_scope::text || ':' || @scope_key::text, 0));

-- name: SumSponsoredLamports :one
SELECT coalesce(sum(lamports), 0)::bigint FROM relayer_sponsor_reservations
WHERE scope = @scope AND scope_key = @scope_key AND created_at > @created_after AND released_at IS NULL;

-- name: InsertSponsorReservation :exec
INSERT INTO relayer_sponsor_reservations (ref, scope, scope_key, lamports)
VALUES (@ref, @scope, @scope_key, @lamports);

-- name: ReleaseSponsorReservations :execrows
UPDATE relayer_sponsor_reservations SET released_at = now() WHERE ref = @ref AND released_at IS NULL;
