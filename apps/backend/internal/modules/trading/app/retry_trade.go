package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) RetryTrade(ctx context.Context, userID, swapID uuid.UUID) (Swap, error) {
	var retried ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		standing, err := a.People.Standing(ctx, tx, userID)
		if err != nil {
			return err
		}
		if standing != identity.Active {
			return errs.New(errs.Unauthorized, "the person may not trade")
		}
		failed, err := a.findSwap(ctx, tx, swapID)
		if err != nil {
			return err
		}
		isMember, err := a.Members.IsMember(ctx, tx, failed.CabalID, userID)
		if err != nil {
			return err
		}
		if !isMember {
			return errs.NewCode(errs.Forbidden, contract.NotCabalMember, "only a member may retry a trade")
		}
		failed, err = a.lockedOp(ctx, tx, swapID)
		if err != nil {
			return err
		}
		retried, err = a.retry(ctx, tx, failed, userID)
		return err
	})
	return Swap{ID: retried.ID, Status: retried.Status}, err
}

func (a App) findSwap(ctx context.Context, tx *db.Tx, swapID uuid.UUID) (ledger.Op, error) {
	op, err := a.Money.Reader.Op(ctx, tx, swapID)
	if errs.CodeOf(err) == errs.NotFound || err == nil && op.Kind != ledger.OpSwap {
		return ledger.Op{}, errs.NewCode(errs.NotFound, contract.SwapNotFound, "no such swap")
	}
	return op, err
}

func (a App) retry(ctx context.Context, tx *db.Tx, failed ledger.Op, userID uuid.UUID) (ledger.Op, error) {
	if !isTrade(failed) {
		return ledger.Op{}, notRetryable("a cash-out sale is never retried")
	}
	key := "retry:" + failed.ID.String()
	latest, _, err := a.Money.Reader.LatestSwapOf(ctx, tx, failed.ProposalID)
	if err != nil || latest.RequestKey == key {
		return latest, err
	}
	detail, err := detailOf(failed)
	if err != nil {
		return ledger.Op{}, err
	}
	if latest.ID != failed.ID || failed.Status != ledger.Failed || !domain.IsRetryable(detail.Code) {
		return ledger.Op{}, notRetryable("the swap is not the latest failed attempt")
	}
	if err := a.requireRetryAllowed(ctx, tx, failed, detail); err != nil {
		return ledger.Op{}, err
	}
	op, _, err := a.Money.Store.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpSwap, Status: ledger.Created, RequestKey: key, CabalID: failed.CabalID,
		ProposalID: failed.ProposalID, Side: failed.Side, Asset: failed.Asset,
		Amount: failed.Amount, Units: failed.Units,
		Detail: domain.SwapDetail{
			SlippageBps: detail.SlippageBps, MaxTradeBps: detail.MaxTradeBps, ReservedAt: a.Now(),
		},
	})
	if err != nil {
		return ledger.Op{}, err
	}
	if err := a.reserve(ctx, tx, op); err != nil {
		return ledger.Op{}, err
	}
	return op, emit(ctx, tx, op.CabalID, events.ByUser(userID), contract.TradeRetryRequested{
		Trade: tradeOf(op), FailedSwapID: failed.ID, RequestedBy: userID,
	})
}

func (a App) requireRetryAllowed(
	ctx context.Context, tx *db.Tx, failed ledger.Op, detail domain.SwapDetail,
) error {
	isBusy, err := a.isPotBusy(ctx, tx, failed.CabalID)
	if err != nil {
		return err
	}
	if isBusy {
		return notRetryable("the pot is busy with another trade or a cash-out")
	}
	assets, err := a.Catalog.ByMint(ctx, tx, []string{failed.Asset})
	if err != nil {
		return err
	}
	refusal, err := a.refusal(ctx, tx, order{
		failed.CabalID, assets[failed.Asset], failed.Side, inputOf(failed), detail.MaxTradeBps,
	})
	switch {
	case err != nil:
		return err
	case refusal == contract.InsufficientFunds:
		return errs.NewCode(errs.Conflict, contract.InsufficientFunds, "the pot cannot cover the trade now")
	case refusal == contract.PriceUnavailable:
		return errs.NewCode(errs.Unavailable, contract.PriceUnavailable, "the pot has no fresh price to check the cap")
	case refusal != "":
		return notRetryable("the trade is refused now: " + string(refusal))
	}
	return nil
}

func notRetryable(why string) error {
	return errs.NewCode(errs.Conflict, contract.SwapNotRetryable, why)
}
