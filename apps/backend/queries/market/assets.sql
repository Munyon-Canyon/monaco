-- name: UpsertAsset :one
INSERT INTO assets (
  symbol, mint, decimals, display_name, logo_url, ui_multiplier_num, ui_multiplier_den, ui_multiplier_next_num,
  ui_multiplier_next_den, ui_multiplier_next_at, issuer_tradable, volume_24h_micros, volume_as_of
) VALUES (
  @symbol, @mint, @decimals, @display_name, @logo_url, @ui_multiplier_num, @ui_multiplier_den, @ui_multiplier_next_num,
  @ui_multiplier_next_den, @ui_multiplier_next_at, @issuer_tradable, @volume_24h_micros, @volume_as_of
)
ON CONFLICT (mint) DO UPDATE
SET
  symbol = excluded.symbol, display_name = excluded.display_name, logo_url = excluded.logo_url,
  ui_multiplier_num = excluded.ui_multiplier_num, ui_multiplier_den = excluded.ui_multiplier_den,
  ui_multiplier_next_num = excluded.ui_multiplier_next_num, ui_multiplier_next_den = excluded.ui_multiplier_next_den,
  ui_multiplier_next_at = excluded.ui_multiplier_next_at, issuer_tradable = excluded.issuer_tradable,
  volume_24h_micros = excluded.volume_24h_micros, volume_as_of = excluded.volume_as_of, updated_at = now()
RETURNING id;

-- name: MarkUnlistedAssets :execrows
UPDATE assets SET issuer_tradable = false, updated_at = now()
WHERE issuer_tradable AND NOT mint = ANY(@listed_mints::text[]);

-- name: GetAsset :one
SELECT * FROM assets WHERE id = @id;

-- name: GetAssetBySymbol :one
SELECT * FROM assets WHERE symbol = @symbol AND issuer_tradable;

-- name: GetAssetByMint :one
SELECT * FROM assets WHERE mint = @mint;

-- name: ListEnabledAssets :many
SELECT * FROM assets WHERE enabled ORDER BY popular_rank NULLS LAST, symbol;
