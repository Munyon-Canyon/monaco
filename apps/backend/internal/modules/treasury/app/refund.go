package app

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type RefundOrder struct {
	AdminID uuid.UUID
	FundID  uuid.UUID
	Reason  string
}

func (a App) RefundFundTransfer(ctx context.Context, order RefundOrder) (uuid.UUID, error) {
	order.Reason = strings.TrimSpace(order.Reason)
	if order.Reason == "" {
		return uuid.Nil, errs.New(errs.InvalidInput, "a refund needs a reason")
	}
	fund, err := a.Reader.Op(ctx, a.UoW, order.FundID)
	if err != nil {
		return uuid.Nil, err
	}
	if fund.Kind != ledger.OpFund {
		return uuid.Nil, errs.New(errs.NotFound, "no such fund")
	}
	wallet, err := a.Wallets.Get(ctx, a.UoW, identity.OfCabal(fund.CabalID))
	if err != nil {
		return uuid.Nil, err
	}
	onChain, err := a.Transfers.TokenBalance(ctx, wallet.Address, a.USDC)
	if err != nil {
		return uuid.Nil, rpcError(err)
	}
	var refund ledger.Op
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		fund, err := a.lockOp(ctx, tx, order.FundID)
		if err != nil {
			return err
		}
		if err := a.requireMayRefund(ctx, tx, fund, onChain); err != nil {
			return err
		}
		refund, err = a.openRefund(ctx, tx, fund)
		if err != nil {
			return err
		}
		return emit(ctx, tx, fund.CabalID, events.ByAdmin(order.AdminID), events.AdminAction{
			Action: "fund_refund", TargetType: "money_op", TargetID: fund.ID.String(), Reason: order.Reason,
		})
	})
	if errs.CodeOf(err) == contract.FundRefundTreasuryLow {
		a.alert(ctx, fund, "the pot wallet holds less than the fund to refund")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := a.AdvanceRefund(ctx, refund.ID); err != nil {
		a.Log.WarnContext(ctx, "refund waits for its poller",
			slog.String("op_id", refund.ID.String()), slog.Any("error", err))
	}
	return refund.ID, nil
}

func (a App) requireMayRefund(ctx context.Context, tx *db.Tx, fund ledger.Op, onChain ledger.Amount) error {
	if fund.Status != ledger.Landed {
		return errs.NewCode(errs.Conflict, contract.FundRefundNotLanded, "the fund is "+string(fund.Status))
	}
	plan, err := a.planMint(ctx, tx, fund)
	if err != nil {
		return err
	}
	if plan.canMint {
		return errs.NewCode(errs.Conflict, contract.FundRefundPriceable, "the fund can become shares now")
	}
	inbound, err := a.Reader.Balance(ctx, tx, ledger.Cabal(fund.CabalID), ledger.Inbound, a.USDC)
	if err != nil {
		return err
	}
	if inbound.Cmp(fund.Amount) < 0 || onChain.Cmp(fund.Amount) < 0 {
		return errs.NewCode(errs.Conflict, contract.FundRefundTreasuryLow, "the pot holds less than the refund")
	}
	return nil
}

func (a App) refundUnasked(ctx context.Context, tx *db.Tx, fund ledger.Op) error {
	earlier, err := a.Reader.Children(ctx, tx, fund.ID)
	if err != nil {
		return err
	}
	for _, refund := range earlier {
		if isDue, err := a.isNextAttemptDue(ctx, tx, refund); err != nil || !isDue {
			return err
		}
	}
	_, err = a.openRefund(ctx, tx, fund)
	return err
}

func (a App) openRefund(ctx context.Context, tx *db.Tx, fund ledger.Op) (ledger.Op, error) {
	refund, _, err := a.Store.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpRefund, Status: ledger.Signing, RequestKey: domain.RefundKey(fund.ID), ParentID: fund.ID,
		UserID: fund.UserID, CabalID: fund.CabalID, Asset: a.USDC, Amount: fund.Amount,
	})
	if err != nil {
		return ledger.Op{}, err
	}
	if _, err := a.Store.Retry(ctx, tx, refund.ID); err != nil {
		return ledger.Op{}, err
	}
	return refund, a.step(ctx, tx, fund, ledger.Landed, ledger.Refunding, nil)
}

func (a App) AdvanceRefund(ctx context.Context, opID uuid.UUID) error {
	op, err := a.Reader.Op(ctx, a.UoW, opID)
	if err != nil {
		return err
	}
	if op.Status == ledger.Signing {
		return a.send(ctx, opID, refundFlow{a})
	}
	if op.Status == ledger.Submitted {
		return a.confirm(ctx, opID, refundFlow{a})
	}
	return nil
}

type refundFlow struct{ App }

func (f refundFlow) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	return f.signTransfer(ctx, identity.OfCabal(op.CabalID), identity.OfUser(op.UserID), op.Amount)
}

func (refundFlow) Submitted(context.Context, *db.Tx, ledger.Op, string) error { return nil }

func (f refundFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	if err := f.post(ctx, tx, op, ledger.RefundLand,
		entry(ledger.Cabal(op.CabalID), ledger.Inbound, f.USDC, op.Amount.Neg()),
		entry(ledger.User(op.UserID), ledger.Wallet, f.USDC, op.Amount)); err != nil {
		return err
	}
	if err := f.step(ctx, tx, op, ledger.Submitted, ledger.Settled, nil); err != nil {
		return err
	}
	if err := f.moveFund(ctx, tx, op, ledger.Refunded); err != nil {
		return err
	}
	signature, err := f.signatureOf(ctx, tx, op)
	if err != nil {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.FundRefunded{
		FundID: op.ParentID, RefundID: op.ID, CabalID: op.CabalID, UserID: op.UserID,
		Amount: op.Amount.String(), Signature: signature,
	})
}

func (f refundFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, result ledger.ChainResult) error {
	failure := endCode(result, contract.FundRefundRejected, contract.FundRefundExpired)
	if err := f.step(ctx, tx, op, ledger.Submitted, ledger.Failed, detail{Failure: failure}); err != nil {
		return err
	}
	f.alert(ctx, op, string(failure))
	return f.moveFund(ctx, tx, op, ledger.Landed)
}

func (f refundFlow) moveFund(ctx context.Context, tx *db.Tx, refund ledger.Op, to ledger.OpStatus) error {
	return f.step(ctx, tx, ledger.Op{ID: refund.ParentID, Kind: ledger.OpFund}, ledger.Refunding, to, nil)
}
