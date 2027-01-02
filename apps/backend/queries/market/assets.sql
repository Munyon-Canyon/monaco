-- name: DelistAllAssets :execrows
UPDATE assets SET issuer_tradable = false, updated_at = now() WHERE issuer_tradable;

-- name: UpsertAssets :execrows
INSERT INTO assets (
  symbol, mint, decimals, display_name, logo_url, ui_multiplier_num, ui_multiplier_den, ui_multiplier_next_num,
  ui_multiplier_next_den, ui_multiplier_next_at, issuer_tradable, volume_24h_micros, volume_as_of
)
SELECT
  unnest(@symbols::text[]), unnest(@mints::text[]), unnest(@decimals::smallint[]), unnest(@display_names::text[]),
  nullif(unnest(@logo_urls::text[]), ''), unnest(@multiplier_nums::bigint[]), unnest(@multiplier_dens::bigint[]),
  nullif(unnest(@next_multiplier_nums::bigint[]), 0), nullif(unnest(@next_multiplier_dens::bigint[]), 0),
  nullif(unnest(@next_multiplier_ats::timestamptz[]), '0001-01-01 00:00:00+00'::timestamptz), unnest(@issuer_tradable::boolean[]),
  unnest(@volumes_24h_micros::numeric[]), nullif(unnest(@volumes_as_of::timestamptz[]), '0001-01-01 00:00:00+00'::timestamptz)
ON CONFLICT (mint) DO UPDATE
SET
  symbol = excluded.symbol, display_name = excluded.display_name, logo_url = excluded.logo_url,
  ui_multiplier_num = excluded.ui_multiplier_num, ui_multiplier_den = excluded.ui_multiplier_den,
  ui_multiplier_next_num = excluded.ui_multiplier_next_num, ui_multiplier_next_den = excluded.ui_multiplier_next_den,
  ui_multiplier_next_at = excluded.ui_multiplier_next_at, issuer_tradable = excluded.issuer_tradable,
  volume_24h_micros = excluded.volume_24h_micros, volume_as_of = excluded.volume_as_of, updated_at = now();

-- name: GetAsset :one
SELECT * FROM assets WHERE id = @id;

-- name: GetAssetBySymbol :one
SELECT * FROM assets WHERE symbol = @symbol AND issuer_tradable;

-- name: ListAssetsByMint :many
SELECT * FROM assets WHERE mint = ANY(@mints::text[]);

-- name: LockCatalogSync :exec
SELECT pg_advisory_xact_lock(hashtextextended('market.catalog', 0));

-- name: ListEnabledAssets :many
SELECT * FROM assets WHERE enabled ORDER BY popular_rank NULLS LAST, symbol;
