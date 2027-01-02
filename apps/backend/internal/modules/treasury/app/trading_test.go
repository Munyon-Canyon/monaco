package app_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type tradeEnded struct {
	ParentID  uuid.UUID `json:"parent_id"`
	Confirmed bool      `json:"-"`
}

func (e tradeEnded) EventType() string {
	if e.Confirmed {
		return "trade.confirmed"
	}
	return "trade.failed"
}
func (tradeEnded) EventVersion() int32 { return 1 }

func sliceOf(t *testing.T, op ledger.Op) map[string]ledger.Amount {
	t.Helper()
	var detail struct {
		Slice map[string]ledger.Amount `json:"slice"`
	}
	must(t, json.Unmarshal(op.Detail, &detail))
	return detail.Slice
}

func (w *world) runTrading(ctx context.Context) error {
	selling, err := w.book.Reader.List(ctx, w.uow, ledger.OpPage{
		Kind: ledger.OpCashOut, Statuses: []ledger.OpStatus{ledger.Selling}, Limit: 100,
	})
	if err != nil {
		return err
	}
	for _, op := range selling {
		for asset, units := range sliceOf(w.t, op) {
			if asset == usdc {
				continue
			}
			if err := w.sell(ctx, op, asset, units); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *world) sell(ctx context.Context, parent ledger.Op, asset string, units ledger.Amount) error {
	var sale ledger.Op
	if err := w.uow.Do(ctx, func(tx *db.Tx) (err error) {
		if err := w.book.Store.LockCabal(ctx, tx, w.pot); err != nil {
			return err
		}
		sale, _, err = w.book.Store.Open(ctx, tx, ledger.OpenOp{
			Kind: ledger.OpSwap, Status: ledger.Created, RequestKey: "sell:" + parent.ID.String() + ":" + asset,
			ParentID: parent.ID, CabalID: w.pot, Side: ledger.Sell, Asset: asset, Units: units,
		})
		return err
	}); err != nil {
		return err
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterSellRequest); err != nil {
		return err
	}
	flow := saleFlow{w}
	if w.isSaleFailing && sale.Status == ledger.Created {
		return w.uow.Do(ctx, func(tx *db.Tx) error { return flow.end(ctx, tx, sale, ledger.Created, ledger.Failed) })
	}
	if err := w.book.Cycle.Send(ctx, sale.ID, flow); err != nil {
		return err
	}
	return w.book.Cycle.Confirm(ctx, sale.ID, flow)
}

type saleFlow struct{ w *world }

func (f saleFlow) Sign(_ context.Context, op ledger.Op) (ledger.SignedTx, error) {
	raised, err := ledger.MulDiv(op.Units, ledger.NewAmount(f.w.price*99/100), ledger.NewAmount(100_000_000))
	if err != nil {
		return ledger.SignedTx{}, err
	}
	return f.w.chain.sign(ledger.Delta{Address: addressOf(f.w.pot), Mint: op.Asset, Amount: op.Units.Neg()},
		ledger.Delta{Address: addressOf(f.w.pot), Mint: usdc, Amount: raised})
}

func (saleFlow) Submitted(context.Context, *db.Tx, ledger.Op, string) error { return nil }

func (f saleFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, landing ledger.Landing) error {
	pot, raised := ledger.Cabal(f.w.pot), landing.Deltas[1].Amount
	entries := []ledger.Entry{
		{Owner: pot, Account: ledger.CashOut, Asset: op.Asset, Amount: op.Units.Neg()},
		{Owner: pot, Account: ledger.External, Asset: op.Asset, Amount: op.Units},
		{Owner: pot, Account: ledger.External, Asset: usdc, Amount: raised.Neg()},
		{Owner: pot, Account: ledger.CashOut, Asset: usdc, Amount: raised},
	}
	txn := ledger.Txn{OpID: op.ID, Kind: ledger.CashOutSell, Entries: entries}
	if err := f.w.book.Store.Post(ctx, tx, txn); err != nil {
		return err
	}
	return f.end(ctx, tx, op, ledger.Submitted, ledger.Confirmed)
}

func (f saleFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.ChainResult) error {
	return f.end(ctx, tx, op, ledger.Submitted, ledger.Failed)
}

func (f saleFlow) end(ctx context.Context, tx *db.Tx, op ledger.Op, from, to ledger.OpStatus) error {
	if isMoved, err := f.w.book.Store.Move(ctx, tx, op.ID, from, to, nil); err != nil || !isMoved {
		return errs.Wrap(err, "end a sale")
	}
	return emit(ctx, tx, tradeEnded{ParentID: op.ParentID, Confirmed: to == ledger.Confirmed})
}

func (w *world) openTrade(units int64) (finish func()) {
	w.t.Helper()
	return w.openTradeOf(tesla, units)
}

func (w *world) openTradeOf(mint string, units int64) (finish func()) {
	w.t.Helper()
	ctx, amount, pot := w.t.Context(), ledger.NewAmount(units), ledger.Cabal(w.pot)
	var assetID, proposalID uuid.UUID
	must(w.t, w.uow.QueryRow(ctx, `INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ($1, $1, 8, 'T', true) ON CONFLICT (mint) DO UPDATE SET symbol = $1 RETURNING id`, mint).Scan(&assetID))
	must(
		w.t,
		w.uow.QueryRow(ctx, `INSERT INTO proposals (cabal_id, proposer_id, side, asset_id, amount, quote_out_amount,
		quoted_at, threshold_votes, voter_count, slippage_bps, max_trade_bps, expires_at)
		VALUES ($1, $2, 'buy', $3, $4, 1, now(), 1, 1, 100, 10000, now()) RETURNING id`,
			w.pot, w.ana, assetID, units).Scan(&proposalID),
	)
	var swap ledger.Op
	post := func(tx *db.Tx, kind ledger.TxnKind, entries ...ledger.Entry) error {
		return w.book.Store.Post(ctx, tx, ledger.Txn{OpID: swap.ID, Kind: kind, Entries: entries})
	}
	w.do(func(tx *db.Tx) (err error) {
		if err := w.book.Store.LockCabal(ctx, tx, w.pot); err != nil {
			return err
		}
		swap, _, err = w.book.Store.Open(ctx, tx, ledger.OpenOp{
			Kind: ledger.OpSwap, Status: ledger.Created, RequestKey: "proposal:" + proposalID.String(),
			CabalID: w.pot, ProposalID: proposalID, Side: ledger.Buy, Asset: mint, Amount: amount,
		})
		if err != nil {
			return err
		}
		return post(
			tx,
			ledger.SwapReserve,
			ledger.Entry{Owner: pot, Account: ledger.Treasury, Asset: usdc, Amount: amount.Neg()},
			ledger.Entry{Owner: pot, Account: ledger.Venue, Asset: usdc, Amount: amount},
		)
	})
	return func() {
		w.t.Helper()
		got := ledger.NewAmount(units * 100_000_000 / w.price)
		flow := tradeFlow{saleFlow: saleFlow{w}, mint: mint, spent: amount, got: got, post: post}
		must(w.t, w.book.Cycle.Send(ctx, swap.ID, flow))
		must(w.t, w.book.Cycle.Confirm(ctx, swap.ID, flow))
	}
}

type tradeFlow struct {
	saleFlow
	mint       string
	spent, got ledger.Amount
	post       func(tx *db.Tx, kind ledger.TxnKind, entries ...ledger.Entry) error
}

func (f tradeFlow) Sign(context.Context, ledger.Op) (ledger.SignedTx, error) {
	return f.w.chain.sign(ledger.Delta{Address: addressOf(f.w.pot), Mint: usdc, Amount: f.spent.Neg()},
		ledger.Delta{Address: addressOf(f.w.pot), Mint: f.mint, Amount: f.got})
}

func (f tradeFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	pot := ledger.Cabal(f.w.pot)
	if err := f.post(tx, ledger.SwapFill,
		ledger.Entry{Owner: pot, Account: ledger.Venue, Asset: usdc, Amount: f.spent.Neg()},
		ledger.Entry{Owner: pot, Account: ledger.External, Asset: usdc, Amount: f.spent},
		ledger.Entry{Owner: pot, Account: ledger.External, Asset: f.mint, Amount: f.got.Neg()},
		ledger.Entry{Owner: pot, Account: ledger.Treasury, Asset: f.mint, Amount: f.got}); err != nil {
		return err
	}
	return f.end(ctx, tx, op, ledger.Submitted, ledger.Confirmed)
}
