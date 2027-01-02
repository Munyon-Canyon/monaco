-- name: RefreshLeaderboard :exec
REFRESH MATERIALIZED VIEW CONCURRENTLY leaderboard;

-- name: ListLeaderboard :many
SELECT
  row_number() OVER (ORDER BY leaderboard.return_bps DESC NULLS LAST, gain DESC, subject_id) AS rank,
  subject_id, value::text AS value, gain::text AS gain,
  coalesce(return_bps, 0)::bigint AS return_bps, (return_bps IS NOT NULL)::bool AS has_return
FROM leaderboard
WHERE subject_kind = @subject_kind AND range = @range AND subject_kind <> 'member'
  AND (NOT @only_listed::bool OR subject_id = ANY(@listed_ids::uuid[]))
  AND NOT subject_id = ANY(@hidden_ids::uuid[])
ORDER BY rank LIMIT @max_rows OFFSET @skip_rows;

-- name: ListMembersBoard :many
SELECT
  row_number() OVER (ORDER BY b.return_bps DESC NULLS LAST, coalesce(b.gain, 0) DESC, m.id) AS rank,
  m.id::uuid AS user_id, coalesce(b.value, 0)::text AS value, coalesce(b.gain, 0)::text AS gain,
  coalesce(b.return_bps, 0)::bigint AS return_bps, (b.return_bps IS NOT NULL)::bool AS has_return
FROM unnest(@member_ids::uuid[]) AS m (id)
LEFT JOIN leaderboard b
  ON b.subject_kind = 'member' AND b.range = @range AND b.cabal_id = @cabal_id AND b.subject_id = m.id
WHERE NOT m.id = ANY(@hidden_ids::uuid[])
ORDER BY rank LIMIT @max_rows OFFSET @skip_rows;

-- name: GetSubjectValue :one
SELECT value::text AS value FROM leaderboard
WHERE subject_kind = @subject_kind AND subject_id = @subject_id AND range = 'ALL' AND subject_kind <> 'member';

-- name: LockValuation :exec
SELECT pg_advisory_xact_lock(hashtextextended('ranking.valuation', 0));

-- name: HasUnwrittenPoint :one
SELECT EXISTS (
  SELECT 1 FROM unnest(@cabal_ids::uuid[]) AS c (id)
  WHERE NOT EXISTS (
    SELECT 1 FROM value_points p WHERE p.subject_kind = 'cabal' AND p.subject_id = c.id AND p.ts = @at
  )
);
