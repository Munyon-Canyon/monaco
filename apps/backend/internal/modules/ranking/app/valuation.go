package app

import (
	"context"
	"log/slog"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/store"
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
	Cabals  OpenCabals
	Pots    Pots
	Ledger  Ledger
	Prices  Prices
	History History
	Log     *slog.Logger
	Now     func() time.Time
}

type potReading struct {
	Pot
	cabalID    uuid.UUID
	cabalSeq   int64
	heldShares ledger.Amount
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
		if pot.heldShares.Cmp(pot.TotalShares) != 0 {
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
				slog.String("total_shares", pot.TotalShares.String()),
			)
			continue
		}
		pots = append(pots, pot)
	}
	return pots, broken, nil
}

func (v Valuation) readPot(ctx context.Context, cabalID uuid.UUID) (potReading, error) {
	reading := potReading{cabalID: cabalID}
	err := v.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := v.Ledger.LockCabal(ctx, tx, cabalID); err != nil {
			return errs.Wrap(err, "lock the pot")
		}
		var err error
		if reading.Pot, err = v.Pots.Snapshot(ctx, tx, cabalID); err != nil {
			return errs.Wrap(err, "read the pot")
		}
		reading.Holdings = slices.DeleteFunc(reading.Holdings, func(h Holding) bool { return h.Units.IsZero() })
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

func (v Valuation) value(ctx context.Context, now time.Time, pots []potReading) ([]CabalPoint, error) {
	var mints []string
	for _, pot := range pots {
		for _, holding := range pot.Holdings {
			mints = append(mints, holding.Mint)
		}
	}
	slices.Sort(mints)
	prices, err := v.Prices.Latest(ctx, v.UoW, slices.Compact(mints))
	if err != nil {
		return nil, errs.Wrap(err, "read prices")
	}
	points := make([]CabalPoint, 0, len(pots))
	for _, pot := range pots {
		value := pot.Cash
		for _, holding := range pot.Holdings {
			price, isPriced := prices[holding.Mint]
			if !isPriced || now.Sub(price.At) > maxPriceAge {
				return nil, errs.NewCode(errs.Unavailable, contract.PricesStale, "no fresh price for "+holding.Mint)
			}
			worth, err := worthOf(holding.Units, price)
			if err != nil {
				return nil, err
			}
			value = value.Add(worth)
		}
		points = append(points, CabalPoint{
			CabalID: pot.cabalID, Value: value, TotalShares: pot.TotalShares, CabalSeq: pot.cabalSeq,
		})
	}
	return points, nil
}

func worthOf(units ledger.Amount, price Price) (ledger.Amount, error) {
	unitsPerToken := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(price.Decimals)), nil)
	worth, err := ledger.MulDiv(units, price.MicrosPerToken, ledger.AmountFromBig(unitsPerToken))
	return worth, errs.Wrap(err, "value a holding")
}

func (v Valuation) save(ctx context.Context, at time.Time, points []CabalPoint) error {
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
		written, err := v.History.Append(ctx, tx, at, points)
		if err != nil {
			return errs.Wrap(err, "append pot values")
		}
		if written == 0 {
			return nil
		}
		_, err = tx.Emit(ctx, event)
		return err
	})
}
