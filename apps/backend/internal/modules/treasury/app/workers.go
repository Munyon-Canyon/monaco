package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

const pageSize = 100

func (a App) ConfirmFunds(ctx context.Context) error {
	return a.sweep(ctx, ledger.OpFund, a.AdvanceFund, ledger.Created, ledger.Signing, ledger.Submitted)
}

func (a App) SettleFunds(ctx context.Context) error {
	return a.sweep(ctx, ledger.OpFund, a.AdvanceFund, ledger.Landed)
}

func (a App) ConfirmRefunds(ctx context.Context) error {
	return a.sweep(ctx, ledger.OpRefund, a.AdvanceRefund, ledger.Signing, ledger.Submitted)
}

func (a App) SweepCashOuts(ctx context.Context) error {
	return a.sweep(ctx, ledger.OpCashOut, a.AdvanceCashOut,
		ledger.Queued, ledger.Selling, ledger.Paying, ledger.Signing, ledger.Submitted)
}

func (a App) SweepWindDowns(ctx context.Context) error {
	cabals, err := a.WindDowns.WindingDown(ctx, a.UoW)
	problems := make([]error, 0, 1+len(cabals))
	problems = append(problems, err)
	for _, cabalID := range cabals {
		problems = append(problems, a.AdvanceWindDown(ctx, cabalID))
	}
	return errors.Join(problems...)
}

func (a App) sweep(
	ctx context.Context, kind ledger.OpKind,
	advance func(context.Context, uuid.UUID) error, statuses ...ledger.OpStatus,
) error {
	var problems []error
	page := ledger.OpPage{Kind: kind, Statuses: statuses, Limit: pageSize}
	for {
		ops, err := a.Reader.List(ctx, a.UoW, page)
		if err != nil {
			return errors.Join(append(problems, err)...)
		}
		for _, op := range ops {
			if err := advance(ctx, op.ID); err != nil {
				problems = append(problems, errs.Wrap(err, string(op.Kind)+" "+op.ID.String()))
			}
			page.AfterID = op.ID
		}
		if len(ops) < pageSize {
			return errors.Join(problems...)
		}
	}
}

func (a App) OnSaleEnded(ctx context.Context, event events.Envelope) error {
	if err := faultpoint.Hit(ctx, faultpoint.AfterSellConfirm); err != nil {
		return err
	}
	var sale struct {
		ParentID uuid.UUID `json:"parent_id"`
	}
	if err := decode(event, &sale); err != nil || sale.ParentID == uuid.Nil {
		return err
	}
	return a.AdvanceCashOut(ctx, sale.ParentID)
}

func (a App) OnTradeEnded(ctx context.Context, _ events.Envelope) error {
	return a.sweep(ctx, ledger.OpCashOut, a.AdvanceCashOut, ledger.Queued)
}

func (a App) OnCashOutStarted(ctx context.Context, event events.Envelope) error {
	var started struct {
		CashOutID uuid.UUID `json:"cash_out_id"`
	}
	if err := decode(event, &started); err != nil {
		return err
	}
	return a.AdvanceCashOut(ctx, started.CashOutID)
}

func (a App) OnCabalBanned(ctx context.Context, event events.Envelope) error {
	var banned cabal.CabalWasBanned
	if err := decode(event, &banned); err != nil {
		return err
	}
	return a.AdvanceWindDown(ctx, banned.CabalID)
}

func decode(event events.Envelope, into any) error {
	if err := json.Unmarshal(event.Payload, into); err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "decode event "+event.Type)
	}
	return nil
}
