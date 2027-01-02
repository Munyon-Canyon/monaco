-- name: LockPriceSampling :exec
SELECT pg_advisory_xact_lock(hashtextextended('market.prices', 0));

-- name: InsertAssetPoints :many
INSERT INTO value_points (subject_kind, subject_id, ts, value)
SELECT 'asset', unnest(@asset_ids::uuid[]), unnest(@ats::timestamptz[]), unnest(@prices::numeric[])
ON CONFLICT (subject_kind, subject_id, ts) DO NOTHING
RETURNING subject_id;

-- name: InsertCabalPoints :execrows
INSERT INTO value_points (subject_kind, subject_id, ts, value, total_shares, cabal_seq)
SELECT
  'cabal', unnest(@cabal_ids::uuid[]), @ts::timestamptz, unnest(@pot_values::numeric[]), unnest(@total_shares::numeric[]),
  unnest(@cabal_seqs::bigint[])
ON CONFLICT (subject_kind, subject_id, ts) DO NOTHING;

-- name: ListLatestPrices :many
SELECT a.id AS asset_id, p.ts, p.value
FROM assets a
CROSS JOIN LATERAL (
  SELECT v.ts, v.value FROM value_points v
  WHERE v.subject_kind = 'asset' AND v.subject_id = a.id ORDER BY v.ts DESC LIMIT 1
) p
WHERE a.id = ANY(@asset_ids::uuid[]);

-- name: ListDayOpens :many
SELECT a.id AS asset_id, p.value
FROM assets a
CROSS JOIN LATERAL (
  SELECT v.value FROM value_points v
  WHERE v.subject_kind = 'asset' AND v.subject_id = a.id AND v.ts >= @day_start ORDER BY v.ts LIMIT 1
) p
WHERE a.id = ANY(@asset_ids::uuid[]);

-- name: GetOtherDayExtremes :one
SELECT coalesce(max(value), 0)::numeric AS high, coalesce(min(value), 0)::numeric AS low
FROM value_points
WHERE subject_kind = 'asset' AND subject_id = @asset_id AND ts >= @day_start AND ts < @day_end AND ts <> @sampled_at;

-- name: ListSeries :many
SELECT DISTINCT ON (bucket) date_bin(@bucket_width::interval, ts, 'epoch'::timestamptz)::timestamptz AS bucket, ts, value
FROM value_points
WHERE subject_kind = @subject_kind AND subject_id = @subject_id AND ts >= @from_at AND ts <= @to_at
ORDER BY bucket, ts DESC;
