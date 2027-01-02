package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

const pageSize = 100

func (a App) ConfirmSwaps(ctx context.Context) error {
	live := []ledger.OpStatus{ledger.Created, ledger.Signing, ledger.Submitted}
	return a.eachOp(ctx, a.UoW, ledger.OpSwap, live, func(op ledger.Op) error { return a.advance(ctx, op) })
}

func (a App) SweepWaiting(ctx context.Context) error {
	return a.eachOp(ctx, a.UoW, ledger.OpSwap, []ledger.OpStatus{ledger.Waiting}, func(op ledger.Op) error {
		return a.resumeWaiting(ctx, op.ID)
	})
}

func (a App) eachOp(
	ctx context.Context, q db.Querier, kind ledger.OpKind, statuses []ledger.OpStatus, run func(op ledger.Op) error,
) error {
	var failures []error
	after := uuid.Nil
	for {
		ops, err := a.Money.Reader.List(ctx, q, ledger.OpPage{
			Kind: kind, Statuses: statuses, AfterID: after, Limit: pageSize,
		})
		if err != nil {
			return err
		}
		for _, op := range ops {
			if err := run(op); err != nil {
				failures = append(failures, errs.Wrap(err, string(kind)+" "+op.ID.String()))
			}
			after = op.ID
		}
		if len(ops) < pageSize {
			return errors.Join(failures...)
		}
	}
}

func (a App) advance(ctx context.Context, op ledger.Op) error {
	if op.Status != ledger.Submitted {
		return a.send(ctx, op)
	}
	if err := a.Money.Cycle.Confirm(ctx, op.ID, swapFlow{a}); err != nil {
		return err
	}
	after, err := a.Money.Reader.Op(ctx, a.UoW, op.ID)
	if err != nil {
		return err
	}
	if after.Status == ledger.Stuck {
		a.Log.ErrorContext(ctx, "swap is stuck and its cabal is paused",
			slog.String("swap_id", op.ID.String()), slog.String("cabal_id", op.CabalID.String()))
	}
	if !isTrade(op) && after.Status == ledger.Confirmed {
		return faultpoint.Hit(ctx, faultpoint.AfterSellConfirm)
	}
	return nil
}

func (a App) send(ctx context.Context, op ledger.Op) error {
	sendErr := a.Money.Cycle.Send(ctx, op.ID, swapFlow{a})
	if sendErr == nil {
		return nil
	}
	detail, err := detailOf(op)
	if err != nil {
		return err
	}
	code := errs.CodeOf(sendErr)
	if !domain.IsFinalSigningFailure(code) {
		if !domain.IsSigningOverdue(detail.ReservedAt, a.Now()) {
			return sendErr
		}
		if code != contract.JupiterUnavailable {
			code = contract.SwapFailed
		}
	}
	a.Log.WarnContext(ctx, "swap abandoned before it was signed",
		slog.String("swap_id", op.ID.String()), slog.String("code", string(code)), slog.Any("error", sendErr))
	return a.abandon(ctx, op.ID, code)
}
