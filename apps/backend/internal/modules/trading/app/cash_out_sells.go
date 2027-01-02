package app

import (
	"context"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func (a App) SellCashOut(ctx context.Context, tx *db.Tx, event events.Event) error {
	started, err := events.Decode[treasury.CashOutStarted](event)
	if err != nil {
		return err
	}
	return a.openSells(ctx, tx, started.CashOutID)
}

func (a App) SweepCashOutSells(ctx context.Context) error {
	return a.eachOp(ctx, a.UoW, ledger.OpCashOut, []ledger.OpStatus{ledger.Selling}, func(op ledger.Op) error {
		if err := a.UoW.Do(ctx, func(tx *db.Tx) error { return a.openSells(ctx, tx, op.ID) }); err != nil {
			return err
		}
		return faultpoint.Hit(ctx, faultpoint.AfterSellRequest)
	})
}

func (a App) openSells(ctx context.Context, tx *db.Tx, cashOutID uuid.UUID) error {
	cashOut, err := a.lockedOp(ctx, tx, cashOutID)
	if err != nil || cashOut.Kind != ledger.OpCashOut || cashOut.Status != ledger.Selling {
		return err
	}
	children, err := a.Money.Reader.Children(ctx, tx, cashOut.ID)
	if err != nil {
		return err
	}
	isOpened := map[string]bool{a.Money.USDCMint: true}
	for _, child := range children {
		isOpened[child.Asset] = true
	}
	balances, err := a.Money.Reader.Balances(ctx, tx, ledger.Cabal(cashOut.CabalID))
	if err != nil {
		return err
	}
	for _, b := range balances {
		if b.Account != ledger.CashOut || isOpened[b.Asset] {
			continue
		}
		if err := a.openSell(ctx, tx, cashOut, b.Asset); err != nil {
			return err
		}
	}
	return nil
}

func (a App) openSell(ctx context.Context, tx *db.Tx, cashOut ledger.Op, mint string) error {
	units, err := a.Money.Reader.OpBalance(ctx, tx, cashOut.ID, ledger.CashOut, mint)
	if err != nil || units.Sign() <= 0 {
		return err
	}
	asset, err := a.Mints.ByMint(ctx, tx, mint)
	if err != nil && errs.CodeOf(err) != market.AssetNotFound {
		return err
	}
	pot, err := a.Cabals.Cabal(ctx, tx, cashOut.CabalID)
	if err != nil {
		return err
	}
	status := ledger.Created
	detail := domain.SwapDetail{SlippageBps: pot.Rules.SlippageBps, ReservedAt: a.Now(), Code: untradable(asset)}
	if detail.Code != "" {
		status = ledger.Failed
	}
	op, _, err := a.Money.Store.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpSwap, Status: status, RequestKey: "sell:" + cashOut.ID.String() + ":" + mint,
		ParentID: cashOut.ID, CabalID: cashOut.CabalID, Side: ledger.Sell, Asset: mint, Units: units, Detail: detail,
	})
	if err != nil || status == ledger.Created {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.TradeFailed{Trade: tradeOf(op), Code: detail.Code})
}
