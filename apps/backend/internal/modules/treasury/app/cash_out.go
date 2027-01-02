package app

import (
	"context"
	"log/slog"
	"math/big"
	"slices"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type CashOutOrder struct {
	UserID        uuid.UUID
	CabalID       uuid.UUID
	ClientKey     uuid.UUID
	Shares        *big.Int
	ExpectedValue *big.Int
}

func (a App) CashOut(ctx context.Context, order CashOutOrder) (ledger.Op, error) {
	var op ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.lockBoth(ctx, tx, order.CabalID, order.UserID); err != nil {
			return err
		}
		var opening ledger.Opening
		var err error
		op, opening, err = a.openCashOut(ctx, tx, order.CabalID, order.UserID,
			domain.CashOutKey(order.UserID, order.ClientKey), ledger.AmountFromBig(order.Shares), 0)
		switch {
		case isUnknownCabal(err):
			return insufficientShares()
		case errs.CodeOf(err) == ledger.LiveOpExists:
			return errs.WrapCode(err, errs.Conflict, contract.CashOutInProgress, "open the cash-out")
		case err != nil || opening == ledger.IsExisting:
			return err
		}
		if err := a.requireMayCashOut(ctx, tx, order); err != nil {
			return err
		}
		return a.startCashOut(ctx, tx, op)
	})
	if err != nil {
		return ledger.Op{}, err
	}
	if err := a.AdvanceCashOut(ctx, op.ID); err != nil {
		a.Log.WarnContext(ctx, "cash-out waits for its sweep",
			slog.String("op_id", op.ID.String()), slog.Any("error", err))
	}
	return a.Reader.Op(ctx, a.UoW, op.ID)
}

func insufficientShares() error {
	return errs.NewCode(errs.Conflict, contract.InsufficientShares, "the person holds fewer shares")
}

func (a App) openCashOut(
	ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID, key string, shares ledger.Amount, windDownRound int64,
) (ledger.Op, ledger.Opening, error) {
	return a.Store.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpCashOut, Status: ledger.Queued, RequestKey: key, UserID: userID, CabalID: cabalID,
		Asset: ledger.SharesOf(cabalID), Units: shares, Detail: detail{WindDownRound: windDownRound},
	})
}

func (a App) requireMayCashOut(ctx context.Context, tx *db.Tx, order CashOutOrder) error {
	held, err := a.Reader.Balance(ctx, tx, ledger.User(order.UserID), ledger.Shares, ledger.SharesOf(order.CabalID))
	if err != nil {
		return err
	}
	if held.Cmp(ledger.AmountFromBig(order.Shares)) < 0 {
		return insufficientShares()
	}
	isPaused, err := a.Cabals.IsPaused(ctx, tx, order.CabalID)
	if err != nil {
		return err
	}
	if isPaused {
		return errs.NewCode(errs.Conflict, contract.CabalPaused, "the cabal is paused")
	}
	p, err := a.pot(ctx, tx, order.CabalID)
	if err != nil {
		return err
	}
	if !p.isPriced() {
		if !slices.ContainsFunc(p.stocks(), func(mint string) bool { return !p.isFresh(mint) && !p.isGivenUp(mint) }) {
			return nil
		}
		return errs.NewCode(errs.Unavailable, market.PriceUnavailable, "a stock in the pot has no live price")
	}
	value, err := p.value()
	if err == nil && !domain.IsWithinOnePercent(value.Big(), order.ExpectedValue) {
		return errs.NewCode(errs.Conflict, contract.PotValueChanged, "the pot is now worth "+value.String())
	}
	return err
}

func (a App) startCashOut(ctx context.Context, tx *db.Tx, op ledger.Op) error {
	isTrading, err := a.Reader.HasLiveTrade(ctx, tx, op.CabalID)
	if err != nil || isTrading {
		return err
	}
	d, err := detailOf(op)
	if err != nil {
		return err
	}
	p, err := a.pot(ctx, tx, op.CabalID)
	if err != nil {
		return err
	}
	slice := map[string]ledger.Amount{}
	for asset, holding := range p.treasury {
		part, err := ledger.SliceOf(holding, op.Units, p.shares)
		if err != nil {
			return err
		}
		if !part.IsZero() {
			slice[asset] = part
		}
	}
	if len(slice) == 0 && d.WindDownRound == 0 {
		return a.failCashOut(ctx, tx, op, op.Units, "")
	}
	return a.takeSlice(ctx, tx, op, slice)
}

func (a App) takeSlice(ctx context.Context, tx *db.Tx, op ledger.Op, slice map[string]ledger.Amount) error {
	next, pot := ledger.Paying, ledger.Cabal(op.CabalID)
	entries, named := mintEntries(op.CabalID, op.UserID, op.Units.Neg()), map[string]string{}
	for asset, part := range slice {
		entries = append(entries,
			entry(pot, ledger.Treasury, asset, part.Neg()), entry(pot, ledger.CashOut, asset, part))
		named[asset] = part.String()
		if asset != a.USDC {
			next = ledger.Selling
		}
	}
	if err := a.post(ctx, tx, op, ledger.CashOutStart, entries...); err != nil {
		return err
	}
	if err := a.step(ctx, tx, op, ledger.Queued, next, detail{Slice: slice}); err != nil {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.CashOutStarted{
		CashOutID: op.ID, CabalID: op.CabalID, UserID: op.UserID, Shares: op.Units.String(), Slice: named,
	})
}

func (a App) failCashOut(
	ctx context.Context, tx *db.Tx, op ledger.Op, returned ledger.Amount, failure errs.Code,
) error {
	if err := a.step(ctx, tx, op, op.Status, ledger.Failed, detail{Failure: failure}); err != nil {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.CashOutFailed{
		CashOutID: op.ID, CabalID: op.CabalID, UserID: op.UserID, ReturnedShares: returned.String(), Failure: failure,
	})
}
