-- name: RefreshLeaderboard :exec
REFRESH MATERIALIZED VIEW CONCURRENTLY leaderboard;

-- name: ListLeaderboard :many
SELECT
  row_number() OVER (ORDER BY leaderboard.return_bps DESC NULLS LAST, gain DESC, subject_id) AS rank,
  subject_id, value, gain, coalesce(return_bps, 0)::bigint AS return_bps, (return_bps IS NOT NULL)::bool AS has_return
FROM leaderboard
WHERE subject_kind = @subject_kind AND range = @range AND subject_kind <> 'member'
  AND (NOT @only_listed::bool OR subject_id = ANY(@listed_ids::uuid[]))
  AND NOT subject_id = ANY(@hidden_ids::uuid[])
ORDER BY rank LIMIT @max_rows OFFSET @skip_rows;

-- name: ListMembersBoard :many
SELECT
  row_number() OVER (ORDER BY leaderboard.return_bps DESC NULLS LAST, gain DESC, subject_id) AS rank,
  subject_id AS user_id, value, gain, coalesce(return_bps, 0)::bigint AS return_bps, (return_bps IS NOT NULL)::bool AS has_return
FROM leaderboard
WHERE subject_kind = 'member' AND range = @range AND cabal_id = @cabal_id
  AND subject_id = ANY(@member_ids::uuid[]) AND NOT subject_id = ANY(@hidden_ids::uuid[])
ORDER BY rank LIMIT @max_rows OFFSET @skip_rows;
