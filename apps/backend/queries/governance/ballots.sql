-- name: InsertBallots :exec
INSERT INTO ballots (proposal_id, voter_id) SELECT @proposal_id, unnest(@voter_ids::uuid[]);

-- name: CastBallot :execrows
UPDATE ballots SET choice = @choice::vote_choice, cast_at = now()
WHERE proposal_id = @proposal_id AND voter_id = @voter_id AND choice IS NULL;

-- name: GetBallot :one
SELECT * FROM ballots WHERE proposal_id = @proposal_id AND voter_id = @voter_id;

-- name: ListBallots :many
SELECT * FROM ballots WHERE proposal_id = @proposal_id ORDER BY cast_at NULLS LAST, voter_id;

-- name: TallyBallots :one
SELECT
  count(*) FILTER (WHERE choice = 'yes') AS yes_votes,
  count(*) FILTER (WHERE choice = 'no') AS no_votes,
  count(*) FILTER (WHERE choice IS NULL) AS uncast
FROM ballots WHERE proposal_id = @proposal_id;

-- name: ListUncastVoters :many
SELECT voter_id FROM ballots WHERE proposal_id = @proposal_id AND choice IS NULL ORDER BY voter_id;
