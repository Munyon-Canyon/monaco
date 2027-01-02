-- name: InsertProposal :one
INSERT INTO proposals (
  id, cabal_id, proposer_id, side, asset_id, amount, quote_out_amount, quoted_at, threshold_votes, voter_count,
  slippage_bps, max_trade_bps, expires_at
) VALUES (
  md5(@proposer_id::uuid::text || ':' || @request_key::uuid::text)::uuid,
  @cabal_id, @proposer_id::uuid, @side, @asset_id, @amount, @quote_out_amount, @quoted_at, @threshold_votes,
  @voter_count, @slippage_bps, @max_trade_bps, now() + make_interval(secs => @expiry_seconds::int)
)
ON CONFLICT (id) DO NOTHING
RETURNING *;

-- name: GetProposalByRequest :one
SELECT * FROM proposals WHERE id = md5(@proposer_id::uuid::text || ':' || @request_key::uuid::text)::uuid;

-- name: GetProposal :one
SELECT * FROM proposals WHERE id = @id;

-- name: LockProposal :one
SELECT sqlc.embed(proposals), (expires_at <= now())::bool AS is_past_expiry FROM proposals WHERE id = @id FOR UPDATE;

-- name: ListCabalProposals :many
SELECT * FROM proposals
WHERE cabal_id = @cabal_id AND (created_at, id) < (@before_created_at::timestamptz, @before_id::uuid)
ORDER BY created_at DESC, id DESC LIMIT @max_rows;

-- name: ListOpenProposals :many
SELECT * FROM proposals WHERE cabal_id = @cabal_id AND status = 'open' ORDER BY created_at DESC, id DESC;

-- name: ListOpenProposalIDsByProposer :many
SELECT id FROM proposals WHERE proposer_id = @proposer_id AND status = 'open' ORDER BY id;

-- name: ListClosingProposals :many
SELECT * FROM proposals
WHERE status = 'open' AND expires_at > now() AND expires_at <= @expires_before::timestamptz ORDER BY expires_at, id;

-- name: CloseProposal :execrows
UPDATE proposals SET status = @to_status, closed_at = now(), updated_at = now() WHERE id = @id AND status = 'open';

-- name: MoveClosedProposal :execrows
UPDATE proposals SET status = @to_status, updated_at = now()
WHERE id = @id AND status = @from_status AND status <> 'open';

-- name: ExpireProposals :many
UPDATE proposals SET status = 'expired', closed_at = now(), updated_at = now()
WHERE id IN (
  SELECT p.id FROM proposals p
  WHERE p.status = 'open' AND p.expires_at <= now() ORDER BY p.expires_at LIMIT @max_rows FOR UPDATE SKIP LOCKED
)
RETURNING id, cabal_id;
