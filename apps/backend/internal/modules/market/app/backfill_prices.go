package app

import (
	"context"
	"math/big"
	"slices"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	backfillBatch  = 365
	rateLimitPause = time.Minute
	maxPauses      = 5
)

func (a App) BackfillPrices(ctx context.Context, symbol string) error {
	assets, err := a.assetsToBackfill(ctx, symbol)
	if err != nil {
		return err
	}
	today, err := domain.TradingDayStart(a.Now())
	if err != nil {
		return err
	}
	for _, asset := range assets {
		prices, err := a.dailyPrices(ctx, asset.Mint)
		if err != nil {
			return err
		}
		prices = slices.DeleteFunc(prices, func(p coingecko.DailyPrice) bool {
			return p.MicrosPerShare <= 0 || !p.At.Before(today)
		})
		slices.SortFunc(prices, func(x, y coingecko.DailyPrice) int { return x.At.Compare(y.At) })
		for batch := range slices.Chunk(prices, backfillBatch) {
			if err := a.insertDaily(ctx, asset, batch); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a App) assetsToBackfill(ctx context.Context, symbol string) ([]store.Asset, error) {
	q := store.New(a.UoW)
	if symbol == "" {
		assets, err := q.ListEnabledAssets(ctx)
		return assets, errs.Wrap(err, "list enabled assets")
	}
	asset, err := q.GetAssetBySymbol(ctx, symbol)
	return []store.Asset{asset}, findError(err)
}

func (a App) dailyPrices(ctx context.Context, mint string) ([]coingecko.DailyPrice, error) {
	for pauses := 0; ; pauses++ {
		prices, err := a.CoinGecko.DailyPrices(ctx, mint)
		if err == nil {
			return prices, nil
		}
		if errs.ClassOf(err) != errs.RateLimited {
			return nil, errs.WrapCode(err, errs.Unavailable, contract.UpstreamUnavailable, "read daily prices")
		}
		if pauses == maxPauses {
			return nil, errs.Wrap(err, "read daily prices")
		}
		if err := a.Pause(ctx, rateLimitPause); err != nil {
			return nil, errs.Wrap(err, "wait for the CoinGecko limit")
		}
	}
}

func (a App) insertDaily(ctx context.Context, asset store.Asset, prices []coingecko.DailyPrice) error {
	var rows store.InsertAssetPointsParams
	for _, p := range prices {
		rows.AssetIds = append(rows.AssetIds, asset.ID)
		rows.Ats = append(rows.Ats, p.At)
		rows.Prices = append(rows.Prices, numeric(big.NewInt(p.MicrosPerShare)))
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		_, err := store.New(tx).InsertAssetPoints(ctx, rows)
		return errs.Wrap(err, "insert daily prices")
	})
}
