package app

import (
	"context"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const priceTimeout = 20 * time.Second

func (a App) SamplePrices(ctx context.Context) error {
	minute := a.Now().UTC().Truncate(time.Minute)
	dayStart, err := domain.TradingDayStart(minute)
	if err != nil {
		return err
	}
	prices, err := a.readPrices(ctx)
	if err != nil || len(prices) == 0 {
		return err
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		q := store.New(tx)
		if err := q.LockPriceSampling(ctx); err != nil {
			return errs.Wrap(err, "lock price sampling")
		}
		sampled, err := insertSamples(ctx, q, minute, prices)
		if err != nil || len(sampled) == 0 {
			return err
		}
		if err := emit(ctx, tx, "prices", contract.PriceTick{Minute: minute}); err != nil {
			return err
		}
		return announceMoves(ctx, tx, sampled, prices, minute, dayStart)
	})
}

func (a App) readPrices(ctx context.Context) (map[uuid.UUID]*big.Int, error) {
	assets, err := store.New(a.UoW).ListEnabledAssets(ctx)
	if err != nil {
		return nil, errs.Wrap(err, "list enabled assets")
	}
	if len(assets) == 0 {
		return map[uuid.UUID]*big.Int{}, nil
	}
	mints := make([]string, len(assets))
	for i, asset := range assets {
		mints[i] = asset.Mint
	}
	ctx, cancel := context.WithTimeout(ctx, priceTimeout)
	defer cancel()
	answer, err := a.Jupiter.MicrosPerShare(ctx, mints)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, errs.WrapCode(err, errs.Unavailable, contract.UpstreamTimeout, "read prices")
	}
	if err != nil {
		return nil, errs.WrapCode(err, errs.Unavailable, contract.JupiterUnavailable, "read prices")
	}
	prices := make(map[uuid.UUID]*big.Int, len(assets))
	for _, asset := range assets {
		if price := answer[asset.Mint]; price > 0 {
			prices[asset.ID] = big.NewInt(price)
		}
	}
	return prices, nil
}

func insertSamples(
	ctx context.Context, q *store.Queries, minute time.Time, prices map[uuid.UUID]*big.Int,
) ([]uuid.UUID, error) {
	var rows store.InsertAssetPointsParams
	for id, price := range prices {
		rows.AssetIds = append(rows.AssetIds, id)
		rows.Ats = append(rows.Ats, minute)
		rows.Prices = append(rows.Prices, numeric(price))
	}
	sampled, err := q.InsertAssetPoints(ctx, rows)
	return sampled, errs.Wrap(err, "insert price samples")
}

func announceMoves(
	ctx context.Context, tx *db.Tx, sampled []uuid.UUID, prices map[uuid.UUID]*big.Int, minute, dayStart time.Time,
) error {
	opens, err := store.New(tx).ListDayOpens(ctx, store.ListDayOpensParams{DayStart: dayStart, AssetIds: sampled})
	if err != nil {
		return errs.Wrap(err, "read day opens")
	}
	for _, open := range opens {
		now := quote{open.AssetID, integer(open.Value), prices[open.AssetID], dayStart, minute}
		if err := announceMove(ctx, tx, now); err != nil {
			return err
		}
	}
	return nil
}

type quote struct {
	assetID  uuid.UUID
	open     *big.Int
	price    *big.Int
	dayStart time.Time
	minute   time.Time
}

func announceMove(ctx context.Context, tx *db.Tx, now quote) error {
	move := domain.MoveSince(now.open, now.price)
	if !move.IsBig() {
		return nil
	}
	others, err := store.New(tx).GetOtherDayExtremes(ctx, store.GetOtherDayExtremesParams{
		AssetID: now.assetID, DayStart: now.dayStart, DayEnd: now.dayStart.AddDate(0, 0, 1), SampledAt: now.minute,
	})
	if err != nil {
		return errs.Wrap(err, "read the day's other prices")
	}
	extreme := others.High
	if move.Direction == contract.Down {
		extreme = others.Low
	}
	if domain.MoveSince(now.open, integer(extreme)).Direction == move.Direction {
		return nil
	}
	return emit(ctx, tx, now.assetID.String(), contract.AssetPriceMoved{
		AssetID: now.assetID, Direction: move.Direction, ChangeBps: move.ChangeBps,
		TradingDay: now.dayStart.Format(time.DateOnly),
	})
}

func emit(ctx context.Context, tx *db.Tx, subject string, payload events.Payload) error {
	event, err := events.New(subject, events.BySystem(), payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}
