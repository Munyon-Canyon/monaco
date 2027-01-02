package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Assets struct{}

func (Assets) Asset(ctx context.Context, q db.Querier, id uuid.UUID) (contract.Asset, error) {
	row, err := store.New(q).GetAsset(ctx, id)
	return toAsset(row), findError(err)
}

func (Assets) BySymbol(ctx context.Context, q db.Querier, symbol string) (contract.Asset, error) {
	row, err := store.New(q).GetAssetBySymbol(ctx, symbol)
	return toAsset(row), findError(err)
}

func (Assets) ByMint(ctx context.Context, q db.Querier, mints []string) (map[string]contract.Asset, error) {
	rows, err := store.New(q).ListAssetsByMint(ctx, mints)
	if err != nil {
		return nil, errs.Wrap(err, "list assets by mint")
	}
	assets := make(map[string]contract.Asset, len(rows))
	for _, row := range rows {
		assets[row.Mint] = toAsset(row)
	}
	return assets, nil
}

func (a Assets) Tradable(ctx context.Context, q db.Querier, id uuid.UUID) (contract.Tradability, error) {
	asset, err := a.Asset(ctx, q, id)
	return asset.Tradability, err
}

func toAsset(row store.Asset) contract.Asset {
	listing := domain.Listing{
		IsEnabled: row.Enabled, IsIssuerTradable: row.IssuerTradable,
		HasOverride: row.TradableOverride.Valid, Override: row.TradableOverride.Bool,
	}
	return contract.Asset{
		ID:          row.ID,
		Symbol:      row.Symbol,
		Mint:        row.Mint,
		Decimals:    row.Decimals,
		DisplayName: row.DisplayName,
		LogoURL:     row.LogoUrl.String,
		Multiplier:  contract.Multiplier{Num: row.UiMultiplierNum, Den: row.UiMultiplierDen},
		NextMultiplier: contract.NextMultiplier{
			Multiplier: contract.Multiplier{Num: row.UiMultiplierNextNum.Int64, Den: row.UiMultiplierNextDen.Int64},
			At:         row.UiMultiplierNextAt.Time,
		},
		Tradability: listing.Tradability(),
	}
}

func findError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewCode(errs.NotFound, contract.AssetNotFound, "no such stock")
	}
	return errs.Wrap(err, "find asset")
}
