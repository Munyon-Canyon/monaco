package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const payoutAlertsFrom = 3

func (a App) AdvanceCashOut(ctx context.Context, opID uuid.UUID) error {
	var op ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		var err error
		op, err = a.settleCashOut(ctx, tx, opID)
		return err
	})
	if err != nil {
		return err
	}
	if op.Status == ledger.Paying {
		isDue, err := a.isNextAttemptDue(ctx, a.UoW, op)
		if err != nil || !isDue {
			return err
		}
		return a.send(ctx, opID, payoutFlow{a})
	}
	if op.Status == ledger.Signing {
		return a.send(ctx, opID, payoutFlow{a})
	}
	if op.Status == ledger.Submitted {
		return a.confirm(ctx, opID, payoutFlow{a})
	}
	return nil
}

func (a App) settleCashOut(ctx context.Context, tx *db.Tx, opID uuid.UUID) (ledger.Op, error) {
	op, err := a.lockOp(ctx, tx, opID)
	if err != nil {
		return ledger.Op{}, err
	}
	for _, step := range []struct {
		from ledger.OpStatus
		run  func(context.Context, *db.Tx, ledger.Op) error
	}{{ledger.Queued, a.startCashOut}, {ledger.Selling, a.settleSales}, {ledger.Paying, a.failIfNothingToPay}} {
		if op.Status != step.from {
			continue
		}
		if err := step.run(ctx, tx, op); err != nil {
			return ledger.Op{}, err
		}
		if op, err = a.Reader.Op(ctx, tx, opID); err != nil {
			return ledger.Op{}, err
		}
	}
	return op, nil
}

func (a App) failIfNothingToPay(ctx context.Context, tx *db.Tx, op ledger.Op) error {
	payout, err := a.Reader.OpBalance(ctx, tx, op.ID, ledger.CashOut, a.USDC)
	if err != nil || !payout.IsZero() {
		return err
	}
	returned, failure, err := a.returnedShares(ctx, tx, op)
	if err != nil {
		return err
	}
	return a.failCashOut(ctx, tx, op, returned, failure)
}

func (a App) settleSales(ctx context.Context, tx *db.Tx, op ledger.Op) error {
	d, err := detailOf(op)
	if err != nil {
		return err
	}
	sales, err := a.Reader.Children(ctx, tx, op.ID)
	if err != nil {
		return err
	}
	stocks := len(d.Slice)
	if _, hasCash := d.Slice[a.USDC]; hasCash {
		stocks--
	}
	isDone := len(sales) == stocks
	for _, sale := range sales {
		isSettled := sale.Status == ledger.Confirmed
		if sale.Status == ledger.Failed {
			if isSettled, err = a.returnLeg(ctx, tx, op, sale, d.Slice[sale.Asset]); err != nil {
				return err
			}
		}
		isDone = isDone && isSettled
	}
	if !isDone {
		return nil
	}
	return a.step(ctx, tx, op, ledger.Selling, ledger.Paying, nil)
}

func (a App) returnLeg(
	ctx context.Context, tx *db.Tx, op, sale ledger.Op, units ledger.Amount,
) (isReturned bool, err error) {
	moved, err := a.Reader.OpBalance(ctx, tx, sale.ID, ledger.CashOut, sale.Asset)
	if err != nil || !moved.IsZero() {
		return err == nil, err
	}
	p, err := a.pot(ctx, tx, op.CabalID, sale.Asset)
	if err != nil {
		return false, err
	}
	for _, mint := range append(p.stocks(), sale.Asset) {
		_, isKnown := p.prices[mint]
		switch {
		case p.isFresh(mint):
		case isKnown && p.isGivenUp(mint):
			a.alert(ctx, op, "a failed sale returned at an old price of "+mint)
		default:
			return false, nil
		}
	}
	value, err := p.value()
	if err != nil {
		return false, err
	}
	worth, err := p.prices[sale.Asset].worth(units, ledger.MulDiv)
	if err != nil {
		return false, err
	}
	var shares ledger.Amount
	if !worth.IsZero() {
		if shares, err = ledger.MintShares(worth, p.shares, value); err != nil {
			return false, err
		}
	}
	pot := ledger.Cabal(op.CabalID)
	return true, a.post(ctx, tx, sale, ledger.CashOutReturn, append(mintEntries(op.CabalID, op.UserID, shares),
		entry(pot, ledger.CashOut, sale.Asset, units.Neg()), entry(pot, ledger.Treasury, sale.Asset, units))...)
}

func (a App) returnedShares(ctx context.Context, tx *db.Tx, op ledger.Op) (ledger.Amount, errs.Code, error) {
	sales, err := a.Reader.Children(ctx, tx, op.ID)
	if err != nil {
		return ledger.Amount{}, "", err
	}
	var failure errs.Code
	for _, sale := range sales {
		if sale.Status == ledger.Failed {
			failure = contract.SwapFailed
		}
	}
	net, err := a.Reader.OpBalance(ctx, tx, op.ID, ledger.Shares, op.Asset)
	return op.Units.Add(net), failure, err
}

func (a App) isNextAttemptDue(ctx context.Context, q db.Querier, op ledger.Op) (bool, error) {
	attempts, err := a.Reader.ChainTxs(ctx, q, op.ID)
	if err != nil || len(attempts) == 0 {
		return err == nil, err
	}
	if len(attempts) >= payoutAlertsFrom {
		a.alert(ctx, op, "a "+string(op.Kind)+" transfer keeps failing")
	}
	return a.Now().Sub(op.UpdatedAt) >= domain.PayoutBackoff(len(attempts)), nil
}

type payoutFlow struct{ App }

func (f payoutFlow) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	payout, err := f.Reader.OpBalance(ctx, f.UoW, op.ID, ledger.CashOut, f.USDC)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	return f.signTransfer(ctx, identity.OfCabal(op.CabalID), identity.OfUser(op.UserID), payout)
}

func (payoutFlow) Submitted(context.Context, *db.Tx, ledger.Op, string) error { return nil }

func (f payoutFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	payout, err := f.Reader.OpBalance(ctx, tx, op.ID, ledger.CashOut, f.USDC)
	if err != nil {
		return err
	}
	if err := f.post(ctx, tx, op, ledger.CashOutPay,
		entry(ledger.Cabal(op.CabalID), ledger.CashOut, f.USDC, payout.Neg()),
		entry(ledger.User(op.UserID), ledger.Wallet, f.USDC, payout)); err != nil {
		return err
	}
	if err := f.step(ctx, tx, op, ledger.Submitted, ledger.Completed, nil); err != nil {
		return err
	}
	signature, err := f.signatureOf(ctx, tx, op)
	if err != nil {
		return err
	}
	if err := emit(ctx, tx, op.CabalID, events.BySystem(), contract.CashOutCompleted{
		CashOutID: op.ID, CabalID: op.CabalID, UserID: op.UserID, Amount: payout.String(), Signature: signature,
	}); err != nil {
		return err
	}
	returned, failure, err := f.returnedShares(ctx, tx, op)
	if err != nil || failure == "" {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.CashOutPartial{
		CashOutID: op.ID, CabalID: op.CabalID, UserID: op.UserID, ReturnedShares: returned.String(), Failure: failure,
	})
}

func (f payoutFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.ChainResult) error {
	return f.step(ctx, tx, op, ledger.Submitted, ledger.Paying, nil)
}
