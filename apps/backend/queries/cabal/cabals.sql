-- name: InsertCabal :one
INSERT INTO cabals (
  name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds, slippage_bps, max_trade_bps
) VALUES (
  @name, @creator_id, @join_code, @join_mode, @voter_mode, @threshold, @proposal_expiry_seconds, @slippage_bps,
  @max_trade_bps
)
RETURNING id;

-- name: ListCabals :many
SELECT
  id, name, picture_key, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds,
  slippage_bps, max_trade_bps, status, banned_at, closed_at, pause_reasons::text[] AS pause_reasons, paused_at, created_at
FROM cabals WHERE id = ANY(@ids::uuid[]);

-- name: ListWindingDownCabalIDs :many
SELECT id FROM cabals WHERE status = 'winding_down' ORDER BY wind_down_started_at, id;

-- name: GetCabalIDByJoinCode :one
SELECT id FROM cabals WHERE join_code = @join_code;

-- name: LockCabalRow :one
SELECT id, creator_id, status, join_mode, voter_mode, pause_reasons::text[] AS pause_reasons FROM cabals WHERE id = @id FOR NO KEY UPDATE;

-- name: UpdateCabal :execrows
UPDATE cabals
SET
  name = @name, join_mode = @join_mode, voter_mode = @voter_mode, threshold = @threshold,
  proposal_expiry_seconds = @proposal_expiry_seconds, slippage_bps = @slippage_bps, max_trade_bps = @max_trade_bps,
  updated_at = now()
WHERE id = @id;

-- name: SetCabalPicture :execrows
UPDATE cabals SET picture_key = @picture_key, updated_at = now() WHERE id = @id;

-- name: SetCabalCreator :execrows
UPDATE cabals SET creator_id = @creator_id, updated_at = now() WHERE id = @id;

-- name: PauseCabal :execrows
UPDATE cabals
SET
  pause_reasons = array_append(pause_reasons, @reason::pause_reason),
  paused_at = coalesce(paused_at, now()),
  paused_by = CASE WHEN @reason::pause_reason = 'ops' THEN sqlc.narg(paused_by) ELSE paused_by END,
  pause_note = CASE WHEN @reason::pause_reason = 'ops' THEN sqlc.narg(pause_note) ELSE pause_note END,
  updated_at = now()
WHERE id = @id AND NOT @reason::pause_reason = ANY(pause_reasons);

-- name: ClearCabalPause :execrows
UPDATE cabals
SET
  pause_reasons = array_remove(pause_reasons, @reason::pause_reason),
  paused_at = CASE WHEN cardinality(pause_reasons) > 1 THEN paused_at END,
  paused_by = CASE WHEN @reason::pause_reason <> 'ops' THEN paused_by END,
  pause_note = CASE WHEN @reason::pause_reason <> 'ops' THEN pause_note END,
  updated_at = now()
WHERE id = @id AND @reason::pause_reason = ANY(pause_reasons);

-- name: BanCabal :execrows
UPDATE cabals SET status = 'winding_down', banned_at = now(), wind_down_started_at = now(), updated_at = now()
WHERE id = @id AND status = 'active';

-- name: CloseCabal :execrows
UPDATE cabals SET status = 'closed', closed_at = now(), updated_at = now() WHERE id = @id AND status = 'winding_down';

-- name: ListCabalIDsOpenOrClosedAfter :many
SELECT id FROM cabals WHERE closed_at IS NULL OR closed_at > @closed_after::timestamptz ORDER BY id;

-- name: ListBannedCabalIDs :many
SELECT id FROM cabals WHERE banned_at IS NOT NULL ORDER BY id;
