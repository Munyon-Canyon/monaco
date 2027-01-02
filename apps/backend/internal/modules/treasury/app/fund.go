package app

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const landedFundAlertsAfter = 24 * time.Hour

type FundOrder struct {
	UserID    uuid.UUID
	CabalID   uuid.UUID
	ClientKey uuid.UUID
	Amount    *big.Int
}

func (a App) FundCabal(ctx context.Context, order FundOrder) (ledger.Op, error) {
	var op ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.lockBoth(ctx, tx, order.CabalID, order.UserID); err != nil {
			return err
		}
		amount := ledger.AmountFromBig(order.Amount)
		var opening ledger.Opening
		var err error
		op, opening, err = a.Store.Open(ctx, tx, ledger.OpenOp{
			Kind: ledger.OpFund, Status: ledger.Created, RequestKey: domain.FundKey(order.UserID, order.ClientKey),
			UserID: order.UserID, CabalID: order.CabalID, Asset: a.USDC, Amount: amount,
		})
		if isUnknownCabal(err) {
			return notMember()
		}
		if err != nil || opening == ledger.IsExisting {
			return err
		}
		if err := a.requireMayFund(ctx, tx, order); err != nil {
			return err
		}
		owner := ledger.User(order.UserID)
		err = a.post(ctx, tx, op, ledger.FundHold,
			entry(owner, ledger.Wallet, a.USDC, amount.Neg()), entry(owner, ledger.HeldCash, a.USDC, amount))
		if errs.CodeOf(err) == ledger.InsufficientBalance {
			return errs.WrapCode(err, errs.Conflict, contract.InsufficientFunds, "hold the fund")
		}
		return err
	})
	if err != nil {
		return ledger.Op{}, err
	}
	return a.sendNewFund(ctx, op)
}

func (a App) sendNewFund(ctx context.Context, op ledger.Op) (ledger.Op, error) {
	if op.Status == ledger.Created {
		if err := a.sendFund(ctx, op.ID); err != nil {
			a.Log.WarnContext(ctx, "fund not sent yet", slog.String("op_id", op.ID.String()), slog.Any("error", err))
		}
	}
	op, err := a.Reader.Op(ctx, a.UoW, op.ID)
	if err != nil {
		return ledger.Op{}, err
	}
	d, err := detailOf(op)
	if err == nil && d.Failure == identity.PrivyUnavailable {
		return ledger.Op{}, errs.NewCode(errs.Unavailable, d.Failure, "the hold was released, use a new key")
	}
	return op, err
}

func notMember() error {
	return errs.NewCode(errs.Forbidden, cabal.NotCabalMember, "only an active member may fund the pot")
}

func isUnknownCabal(err error) bool { return db.ViolatedConstraint(err) == "money_ops_cabal_id_fkey" }

func (a App) requireMayFund(ctx context.Context, tx *db.Tx, order FundOrder) error {
	isMember, err := a.Members.IsMember(ctx, tx, order.CabalID, order.UserID)
	if err != nil {
		return err
	}
	standing, err := a.Users.Standing(ctx, tx, order.UserID)
	if err != nil {
		return err
	}
	if !isMember || standing != identity.Active {
		return notMember()
	}
	isPaused, err := a.Cabals.IsPaused(ctx, tx, order.CabalID)
	if err != nil {
		return err
	}
	isBanned, err := a.isBanned(ctx, tx, order.CabalID)
	switch {
	case err != nil:
		return err
	case isPaused:
		return errs.NewCode(errs.Conflict, contract.CabalPaused, "the cabal is paused")
	case isBanned:
		return errs.NewCode(errs.Conflict, cabal.CabalBanned, "the cabal is banned")
	}
	p, err := a.pot(ctx, tx, order.CabalID)
	if err != nil || p.shares.IsZero() || !p.isPriced() {
		return err
	}
	value, err := p.value()
	if err == nil && value.IsZero() {
		return errs.NewCode(errs.Conflict, contract.PotValueZero, "the pot has shares outstanding and no value")
	}
	return err
}

func (a App) isBanned(ctx context.Context, q db.Querier, cabalID uuid.UUID) (bool, error) {
	group, err := a.Cabals.Cabal(ctx, q, cabalID)
	return group.Status != cabal.Active, err
}

func (a App) sendFund(ctx context.Context, opID uuid.UUID) error {
	err := a.send(ctx, opID, fundFlow{a})
	if errs.CodeOf(err) != identity.PrivyUnavailable {
		return err
	}
	return errors.Join(err, a.releaseFund(context.WithoutCancel(ctx), opID, identity.PrivyUnavailable))
}

func (a App) releaseFund(ctx context.Context, opID uuid.UUID, failure errs.Code) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		op, err := a.lockOp(ctx, tx, opID)
		if err != nil || (op.Status != ledger.Created && op.Status != ledger.Signing) {
			return err
		}
		return a.failFund(ctx, tx, op, failure)
	})
}

func (a App) failFund(ctx context.Context, tx *db.Tx, op ledger.Op, failure errs.Code) error {
	owner := ledger.User(op.UserID)
	if err := a.post(ctx, tx, op, ledger.FundRelease, entry(owner, ledger.HeldCash, a.USDC, op.Amount.Neg()),
		entry(owner, ledger.Wallet, a.USDC, op.Amount)); err != nil {
		return err
	}
	if err := a.step(ctx, tx, op, op.Status, ledger.Failed, detail{Failure: failure}); err != nil {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.FundFailed{
		FundID: op.ID, CabalID: op.CabalID, UserID: op.UserID, Amount: op.Amount.String(), Failure: failure,
	})
}

func (a App) AdvanceFund(ctx context.Context, opID uuid.UUID) error {
	op, err := a.Reader.Op(ctx, a.UoW, opID)
	if err != nil {
		return err
	}
	if op.Status == ledger.Created || op.Status == ledger.Signing {
		isBanned, err := a.isBanned(ctx, a.UoW, op.CabalID)
		if err != nil {
			return err
		}
		if isBanned {
			return a.releaseFund(ctx, opID, cabal.CabalBanned)
		}
		return a.sendFund(ctx, opID)
	}
	if op.Status == ledger.Submitted {
		return a.confirm(ctx, opID, fundFlow{a})
	}
	if op.Status == ledger.Landed {
		if a.Now().Sub(op.CreatedAt) > landedFundAlertsAfter {
			a.alert(ctx, op, "a landed fund has had no shares for a day, refund it")
		}
		return a.UoW.Do(ctx, func(tx *db.Tx) error {
			op, err := a.lockOp(ctx, tx, opID)
			if err != nil || op.Status != ledger.Landed {
				return err
			}
			return a.settleFund(ctx, tx, op)
		})
	}
	return nil
}

type fundFlow struct{ App }

func (f fundFlow) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	return f.signTransfer(ctx, identity.OfUser(op.UserID), identity.OfCabal(op.CabalID), op.Amount)
}

func (fundFlow) Submitted(ctx context.Context, tx *db.Tx, op ledger.Op, signature string) error {
	return emit(ctx, tx, op.CabalID, events.ByUser(op.UserID), contract.FundSubmitted{
		FundID: op.ID, CabalID: op.CabalID, UserID: op.UserID, Amount: op.Amount.String(), Signature: signature,
	})
}

func (f fundFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	if err := f.post(ctx, tx, op, ledger.FundLand,
		entry(ledger.User(op.UserID), ledger.HeldCash, f.USDC, op.Amount.Neg()),
		entry(ledger.Cabal(op.CabalID), ledger.Inbound, f.USDC, op.Amount)); err != nil {
		return err
	}
	if err := f.step(ctx, tx, op, ledger.Submitted, ledger.Landed, nil); err != nil {
		return err
	}
	return f.settleFund(ctx, tx, op)
}

func (f fundFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, result ledger.ChainResult) error {
	return f.failFund(ctx, tx, op, endCode(result, contract.TransferRejected, contract.TransferExpired))
}

func endCode(result ledger.ChainResult, rejected, expired errs.Code) errs.Code {
	if result.Status == ledger.ChainExpired {
		return expired
	}
	return rejected
}

type mintPlan struct {
	shares     ledger.Amount
	canMint    bool
	mustRefund bool
}

func (a App) planMint(ctx context.Context, tx *db.Tx, fund ledger.Op) (mintPlan, error) {
	isBanned, err := a.isBanned(ctx, tx, fund.CabalID)
	if err != nil || isBanned {
		return mintPlan{mustRefund: err == nil}, err
	}
	p, err := a.pot(ctx, tx, fund.CabalID)
	if err != nil || !p.isPriced() {
		return mintPlan{}, err
	}
	value, err := p.value()
	if err != nil {
		return mintPlan{}, err
	}
	shares, err := ledger.MintShares(fund.Amount, p.shares, value)
	if errs.CodeOf(err) == ledger.PotValueZero {
		return mintPlan{}, nil
	}
	return mintPlan{shares: shares, canMint: !shares.IsZero(), mustRefund: shares.IsZero()}, err
}

func (a App) settleFund(ctx context.Context, tx *db.Tx, fund ledger.Op) error {
	plan, err := a.planMint(ctx, tx, fund)
	switch {
	case err != nil:
		return err
	case plan.mustRefund:
		_, err := a.openRefund(ctx, tx, fund)
		return err
	case !plan.canMint:
		return nil
	}
	pot := ledger.Cabal(fund.CabalID)
	entries := append(mintEntries(fund.CabalID, fund.UserID, plan.shares),
		entry(pot, ledger.Inbound, a.USDC, fund.Amount.Neg()), entry(pot, ledger.Treasury, a.USDC, fund.Amount))
	if err := a.post(ctx, tx, fund, ledger.FundMint, entries...); err != nil {
		return err
	}
	if err := a.step(ctx, tx, fund, ledger.Landed, ledger.Settled, nil); err != nil {
		return err
	}
	return emit(ctx, tx, fund.CabalID, events.BySystem(), contract.Funded{
		FundID: fund.ID, CabalID: fund.CabalID, UserID: fund.UserID,
		Amount: fund.Amount.String(), Shares: plan.shares.String(),
	})
}
