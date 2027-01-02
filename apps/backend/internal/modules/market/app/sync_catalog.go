package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) SyncCatalog(ctx context.Context) error {
	tokens, err := a.XStocks.Tokens(ctx)
	if err != nil {
		return errs.WrapCode(err, errs.Unavailable, contract.UpstreamUnavailable, "read the xStocks list")
	}
	tokens = a.usable(ctx, tokens)
	if len(tokens) == 0 {
		return errs.NewCode(errs.Unavailable, contract.UpstreamUnavailable, "the xStocks list holds no usable stock")
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		q := store.New(tx)
		if err := q.LockCatalogSync(ctx); err != nil {
			return errs.Wrap(err, "lock the catalog sync")
		}
		known, err := readStored(ctx, tx, tokens)
		if err != nil {
			return err
		}
		if _, err := q.DelistAllAssets(ctx); err != nil {
			return errs.Wrap(err, "delist assets")
		}
		_, err = q.UpsertAssets(ctx, a.catalogRows(tokens, known))
		return errs.Wrap(err, "upsert assets")
	})
}

type stored struct {
	multipliers domain.Multipliers
	pricedAt    time.Time
}

func readStored(ctx context.Context, tx *db.Tx, tokens []Token) (map[string]stored, error) {
	mints := make([]string, len(tokens))
	for i, t := range tokens {
		mints[i] = t.Mint
	}
	assets, err := Assets{}.ByMint(ctx, tx, mints)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(assets))
	for _, asset := range assets {
		ids = append(ids, asset.ID)
	}
	prices, err := Prices{}.Latest(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	known := make(map[string]stored, len(assets))
	for mint, asset := range assets {
		known[mint] = stored{
			multipliers: domain.Multipliers{Current: asset.Multiplier, Next: asset.NextMultiplier},
			pricedAt:    prices[asset.ID].At,
		}
	}
	return known, nil
}

func (a App) usable(ctx context.Context, tokens []Token) []Token {
	mints, symbols := map[string]bool{}, map[string]bool{}
	var kept []Token
	for _, t := range tokens {
		if !t.isValid() || mints[t.Mint] || t.IsTradable && symbols[t.Symbol] {
			a.Log.WarnContext(
				ctx,
				"skipped an xStocks token",
				slog.String("symbol", t.Symbol),
				slog.String("mint", t.Mint),
			)
			continue
		}
		mints[t.Mint] = true
		symbols[t.Symbol] = symbols[t.Symbol] || t.IsTradable
		kept = append(kept, t)
	}
	return kept
}

func (a App) catalogRows(tokens []Token, known map[string]stored) store.UpsertAssetsParams {
	var rows store.UpsertAssetsParams
	now := a.Now()
	for _, t := range tokens {
		multipliers := domain.Multipliers{Current: t.Multiplier, Next: t.NextMultiplier}
		if old, isKnown := known[t.Mint]; isKnown {
			multipliers = old.multipliers.Update(multipliers, now, old.pricedAt)
		}
		current, next := multipliers.Current, multipliers.Next
		var volumeAsOf time.Time
		if t.Volume24h != nil {
			volumeAsOf = now
		}
		rows.Symbols = append(rows.Symbols, t.Symbol)
		rows.Mints = append(rows.Mints, t.Mint)
		rows.Decimals = append(rows.Decimals, t.Decimals)
		rows.DisplayNames = append(rows.DisplayNames, t.DisplayName)
		rows.LogoUrls = append(rows.LogoUrls, t.LogoURL)
		rows.MultiplierNums = append(rows.MultiplierNums, current.Num)
		rows.MultiplierDens = append(rows.MultiplierDens, current.Den)
		rows.NextMultiplierNums = append(rows.NextMultiplierNums, next.Num)
		rows.NextMultiplierDens = append(rows.NextMultiplierDens, next.Den)
		rows.NextMultiplierAts = append(rows.NextMultiplierAts, next.At)
		rows.IssuerTradable = append(rows.IssuerTradable, t.IsTradable)
		rows.Volumes24hMicros = append(rows.Volumes24hMicros, numeric(t.Volume24h))
		rows.VolumesAsOf = append(rows.VolumesAsOf, volumeAsOf)
	}
	return rows
}
