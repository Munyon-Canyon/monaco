package app

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) listedPrices(ctx context.Context, q db.Querier, mints []string) (map[string]domain.Price, error) {
	assets, err := a.Catalog.ByMint(ctx, q, mints)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(assets))
	for _, asset := range assets {
		ids = append(ids, asset.ID)
	}
	latest, err := a.Prices.Latest(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	now := a.Now()
	prices := map[string]domain.Price{}
	for _, asset := range assets {
		quoted, isPriced := latest[asset.ID]
		if !isPriced || !domain.IsFreshPrice(quoted.MicrosPerShare, quoted.At, now) {
			return nil, errs.NewCode(errs.Unavailable, contract.PriceUnavailable, "no fresh price for "+asset.Mint)
		}
		shares := asset.SharesPerToken(now)
		prices[asset.Mint] = domain.PriceOfUnits(quoted.MicrosPerShare, shares.Num, shares.Den, asset.Decimals)
	}
	prices[a.Money.USDCMint] = domain.Price{Micros: big.NewInt(1), Units: big.NewInt(1)}
	return prices, nil
}
