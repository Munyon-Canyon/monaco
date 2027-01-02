package app

import (
	"context"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) SyncCatalog(ctx context.Context) error {
	tokens, err := a.XStocks.Tokens(ctx)
	if err != nil {
		return errs.WrapCode(err, errs.Unavailable, contract.UpstreamUnavailable, "read the xStocks list")
	}
	if len(tokens) == 0 {
		return errs.NewCode(errs.Unavailable, contract.UpstreamUnavailable, "the xStocks list came back empty")
	}
	rows := a.catalogRows(tokens)
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		q := store.New(tx)
		if _, err := q.DelistAllAssets(ctx); err != nil {
			return errs.Wrap(err, "delist assets")
		}
		_, err := q.UpsertAssets(ctx, rows)
		return errs.Wrap(err, "upsert assets")
	})
}

func (a App) catalogRows(tokens []Token) store.UpsertAssetsParams {
	var rows store.UpsertAssetsParams
	for _, t := range tokens {
		next := t.NextMultiplier
		var volumeAsOf time.Time
		if t.Volume24h != nil {
			volumeAsOf = a.Now()
		}
		rows.Symbols = append(rows.Symbols, t.Symbol)
		rows.Mints = append(rows.Mints, t.Mint)
		rows.Decimals = append(rows.Decimals, t.Decimals)
		rows.DisplayNames = append(rows.DisplayNames, t.DisplayName)
		rows.LogoUrls = append(rows.LogoUrls, t.LogoURL)
		rows.MultiplierNums = append(rows.MultiplierNums, t.Multiplier.Num)
		rows.MultiplierDens = append(rows.MultiplierDens, t.Multiplier.Den)
		rows.NextMultiplierNums = append(rows.NextMultiplierNums, next.Num)
		rows.NextMultiplierDens = append(rows.NextMultiplierDens, next.Den)
		rows.NextMultiplierAts = append(rows.NextMultiplierAts, next.At)
		rows.IssuerTradable = append(rows.IssuerTradable, t.IsTradable)
		rows.Volumes24hMicros = append(rows.Volumes24hMicros, numeric(t.Volume24h))
		rows.VolumesAsOf = append(rows.VolumesAsOf, volumeAsOf)
	}
	return rows
}
