package app

import (
	"context"
	"log/slog"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/store"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const (
	maxPriceAge    = 5 * time.Minute
	closedPotGrace = time.Hour
)

type Valuation struct {
	UoW     *db.UnitOfWork
	Cabals  cabal.Census
	Pots    treasury.Pots
	Ledger  ledger.BalanceReader
	Catalog market.Catalog
	Prices  market.Prices
	History market.History
	USDC    string
	Log     *slog.Logger
	Now     func() time.Time
}

type potReading struct {
	cabalID     uuid.UUID
	cabalSeq    int64
	units       map[string]ledger.Amount
	totalShares ledger.Amount
	heldShares  ledger.Amount
}

func (v Valuation) RunValuation(ctx context.Context) error {
	now := v.Now()
	pots, broken, err := v.readPots(ctx, now.Add(-closedPotGrace))
	if err != nil {
		return err
	}
	points, err := v.value(ctx, now, pots)
	if err != nil {
		return err
	}
	if err := v.save(ctx, now.UTC().Truncate(time.Minute), points); err != nil {
		return err
	}
	if err := store.New(v.UoW).RefreshLeaderboard(ctx); err != nil {
		return errs.Wrap(err, "refresh the leaderboard")
	}
	if broken > 0 {
		return errs.NewCode(
			errs.Internal,
			contract.ConservationBroken,
			"a pot's shares do not add up, so it was skipped",
		)
	}
	return nil
}

func (v Valuation) readPots(ctx context.Context, closedAfter time.Time) (pots []potReading, broken int, err error) {
	cabalIDs, err := v.Cabals.OpenOrClosedAfter(ctx, v.UoW, closedAfter)
	if err != nil {
		return nil, 0, errs.Wrap(err, "list the cabals to value")
	}
	for _, cabalID := range cabalIDs {
		pot, err := v.readPot(ctx, cabalID)
		if err != nil {
			return nil, 0, err
		}
		if pot.heldShares.Cmp(pot.totalShares) != 0 {
			broken++
			v.Log.ErrorContext(
				ctx,
				"pot shares do not add up",
				slog.String("code", string(contract.ConservationBroken)),
				slog.String("cabal_id", cabalID.String()),
				slog.String(
					"member_shares",
					pot.heldShares.String(),
				),
				slog.String("total_shares", pot.totalShares.String()),
			)
			continue
		}
		pots = append(pots, pot)
	}
	return pots, broken, nil
}

func (v Valuation) readPot(ctx context.Context, cabalID uuid.UUID) (potReading, error) {
	reading := potReading{cabalID: cabalID, units: map[string]ledger.Amount{}}
	err := v.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := v.Pots.LockCabal(ctx, tx, cabalID); err != nil {
			return errs.Wrap(err, "lock the pot")
		}
		pot, err := v.Pots.Snapshot(ctx, tx, cabalID)
		if err != nil {
			return errs.Wrap(err, "read the pot")
		}
		reading.totalShares = ledger.AmountFromBig(pot.TotalShares)
		for _, held := range []map[string]*big.Int{pot.Treasury, pot.Venue} {
			for mint, units := range held {
				reading.units[mint] = reading.units[mint].Add(ledger.AmountFromBig(units))
			}
		}
		maps.DeleteFunc(reading.units, func(_ string, units ledger.Amount) bool { return units.IsZero() })
		if reading.cabalSeq, err = v.Ledger.CabalSeq(ctx, tx, cabalID); err != nil {
			return errs.Wrap(err, "read the pot's sequence")
		}
		holders, err := v.Ledger.Holders(ctx, tx, cabalID)
		for _, holder := range holders {
			reading.heldShares = reading.heldShares.Add(holder.Shares)
		}
		return errs.Wrap(err, "read the pot's share holders")
	})
	return reading, err
}

func (v Valuation) value(ctx context.Context, now time.Time, pots []potReading) ([]market.CabalPoint, error) {
	assets, err := v.Catalog.ByMint(ctx, v.UoW, v.stocksOf(pots))
	if err != nil {
		return nil, errs.Wrap(err, "read the held assets")
	}
	assetIDs := make([]uuid.UUID, 0, len(assets))
	for _, asset := range assets {
		assetIDs = append(assetIDs, asset.ID)
	}
	prices, err := v.Prices.Latest(ctx, v.UoW, assetIDs)
	if err != nil {
		return nil, errs.Wrap(err, "read prices")
	}
	points := make([]market.CabalPoint, 0, len(pots))
	for _, pot := range pots {
		value := pot.units[v.USDC]
		for _, mint := range v.stocksOf([]potReading{pot}) {
			asset := assets[mint]
			price, isPriced := prices[asset.ID]
			if !isPriced || !isUsable(price, asset, now) {
				return nil, errs.NewCode(errs.Unavailable, contract.PricesStale, "no fresh price for "+mint)
			}
			worth, err := worthOf(pot.units[mint], price, asset, now)
			if err != nil {
				return nil, err
			}
			value = value.Add(worth)
		}
		points = append(points, market.CabalPoint{
			CabalID: pot.cabalID, PotMicros: value.Big(), TotalShares: pot.totalShares.Big(), CabalSeq: pot.cabalSeq,
		})
	}
	return points, nil
}

func (v Valuation) stocksOf(pots []potReading) []string {
	stocks := map[string]bool{}
	for _, pot := range pots {
		for mint := range pot.units {
			stocks[mint] = true
		}
	}
	delete(stocks, v.USDC)
	return slices.Sorted(maps.Keys(stocks))
}

func isUsable(price market.Price, asset market.Asset, now time.Time) bool {
	return now.Sub(price.At) <= maxPriceAge && asset.SharesPerToken(price.At) == asset.SharesPerToken(now)
}

func worthOf(units ledger.Amount, price market.Price, asset market.Asset, now time.Time) (ledger.Amount, error) {
	sharesPerToken := asset.SharesPerToken(now)
	microsPerToken := new(big.Int).Mul(price.MicrosPerShare, big.NewInt(sharesPerToken.Num))
	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(asset.Decimals)), nil)
	divisor.Mul(divisor, big.NewInt(sharesPerToken.Den))
	worth, err := ledger.MulDiv(units, ledger.AmountFromBig(microsPerToken), ledger.AmountFromBig(divisor))
	return worth, errs.Wrap(err, "value a holding")
}

func (v Valuation) save(ctx context.Context, at time.Time, points []market.CabalPoint) error {
	if len(points) == 0 {
		return nil
	}
	snapshot := contract.SnapshotWritten{At: at}
	for _, point := range points {
		snapshot.CabalIDs = append(snapshot.CabalIDs, point.CabalID)
	}
	event, err := events.New(at.Format(time.RFC3339), events.BySystem(), snapshot)
	if err != nil {
		return err
	}
	return v.UoW.Do(ctx, func(tx *db.Tx) error {
		q := store.New(tx)
		if err := q.LockValuation(ctx); err != nil {
			return errs.Wrap(err, "lock the valuation")
		}
		isNew, err := q.HasUnwrittenPoint(ctx, store.HasUnwrittenPointParams{CabalIds: snapshot.CabalIDs, At: at})
		if err != nil || !isNew {
			return errs.Wrap(err, "look for this minute's points")
		}
		if err := v.History.Append(ctx, tx, at, points); err != nil {
			return errs.Wrap(err, "append pot values")
		}
		_, err = tx.Emit(ctx, event)
		return err
	})
}
