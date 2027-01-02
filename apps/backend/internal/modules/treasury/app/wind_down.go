package app

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) AdvanceWindDown(ctx context.Context, cabalID uuid.UUID) error {
	group, err := a.Cabals.Cabal(ctx, a.UoW, cabalID)
	if err != nil || group.Status != cabal.WindingDown {
		return err
	}
	holders, err := a.Reader.Holders(ctx, a.UoW, cabalID)
	if err != nil {
		return err
	}
	before, err := store.New(a.UoW).ListLiveOpsOfCabal(ctx, cabalID)
	if err != nil {
		return errs.Wrap(err, "list the live ops of a cabal")
	}
	isRoundOver := !slices.ContainsFunc(before, func(op store.ListLiveOpsOfCabalRow) bool {
		return ledger.OpKind(op.Kind) == ledger.OpCashOut
	})
	var problems []error
	for _, holder := range holders {
		problems = append(problems, a.cashOutHolder(ctx, cabalID, holder.UserID, isRoundOver))
	}
	ops, err := store.New(a.UoW).ListLiveOpsOfCabal(ctx, cabalID)
	if err != nil {
		return errs.Wrap(err, "list the live ops of a cabal")
	}
	for _, op := range ops {
		problems = append(problems, a.advance(ctx, ledger.OpKind(op.Kind), op.ID))
	}
	return errors.Join(append(problems, a.finishWindDown(ctx, cabalID))...)
}

func (a App) advance(ctx context.Context, kind ledger.OpKind, opID uuid.UUID) error {
	if kind == ledger.OpFund {
		return a.AdvanceFund(ctx, opID)
	}
	if kind == ledger.OpRefund {
		return a.AdvanceRefund(ctx, opID)
	}
	if kind == ledger.OpCashOut {
		return a.AdvanceCashOut(ctx, opID)
	}
	return errs.New(errs.Internal, "treasury does not run a "+string(kind))
}

func (a App) cashOutHolder(ctx context.Context, cabalID, userID uuid.UUID, isRoundOver bool) error {
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.lockBoth(ctx, tx, cabalID, userID); err != nil {
			return err
		}
		shares, err := a.Reader.Balance(ctx, tx, ledger.User(userID), ledger.Shares, ledger.SharesOf(cabalID))
		if err != nil || shares.IsZero() {
			return err
		}
		op, err := a.openNextRound(ctx, tx, cabalID, userID, shares, isRoundOver)
		if err != nil || op.ID == uuid.Nil {
			return err
		}
		return a.startCashOut(ctx, tx, op)
	})
	if errs.CodeOf(err) == ledger.LiveOpExists {
		return nil
	}
	return err
}

func (a App) openNextRound(
	ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID, shares ledger.Amount, isRoundOver bool,
) (ledger.Op, error) {
	hourly := domain.HourlyRound(a.Now())
	for _, round := range []int64{1, 2, domain.FastRounds, hourly} {
		if round > 1 && !isRoundOver {
			break
		}
		op, opening, err := a.openCashOut(
			ctx, tx, cabalID, userID, domain.WindDownKey(cabalID, userID, round), shares, round)
		if errs.CodeOf(err) == errs.IdempotencyKeyReused || (err == nil && opening == ledger.IsExisting) {
			continue
		}
		if err == nil && round == hourly {
			a.alert(ctx, op, "a wind-down still has shares after its first rounds")
		}
		return op, err
	}
	return ledger.Op{}, nil
}

func (a App) finishWindDown(ctx context.Context, cabalID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Store.LockCabal(ctx, tx, cabalID); err != nil {
			return err
		}
		holders, err := a.Reader.Holders(ctx, tx, cabalID)
		if err != nil || len(holders) > 0 {
			return err
		}
		ops, err := store.New(tx).ListLiveOpsOfCabal(ctx, cabalID)
		if err != nil || len(ops) > 0 {
			return errs.Wrap(err, "list the live ops of a cabal")
		}
		isTrading, err := a.Reader.HasLiveTrade(ctx, tx, cabalID)
		if err != nil || isTrading {
			return err
		}
		_, err = a.Lifecycle.MarkWoundDown(ctx, tx, cabalID)
		return err
	})
}
