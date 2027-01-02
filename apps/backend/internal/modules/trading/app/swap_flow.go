package app

import (
	"context"
	"math/big"
	"strings"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

type swapFlow struct{ App }

func (f swapFlow) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	detail, err := detailOf(op)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	pot, err := f.Wallets.Get(ctx, f.UoW, identity.OfCabal(op.CabalID))
	if err != nil {
		return ledger.SignedTx{}, err
	}
	if err := f.TopUps.EnsureRent(ctx, pot.Address); err != nil {
		return ledger.SignedTx{}, errs.Wrap(err, "ensure rent")
	}
	input, output := f.mints(op.Side, op.Asset)
	quote, err := f.Jupiter.Quote(ctx, jupiter.QuoteRequest{
		InputMint: input, OutputMint: output, Amount: inputOf(op).Big(), SlippageBps: detail.SlippageBps,
	})
	if err != nil {
		return ledger.SignedTx{}, jupiterError(err, "quote swap")
	}
	unsigned, err := f.Jupiter.BuildSwap(ctx, quote, pot.Address)
	if err != nil {
		return ledger.SignedTx{}, jupiterError(err, "build swap")
	}
	if err := f.requireSafe(ctx, op, detail.SlippageBps, quote.OutAmount, unsigned, pot.Address); err != nil {
		return ledger.SignedTx{}, err
	}
	return f.Signer.SignSwap(ctx, pot, unsigned)
}

func (f swapFlow) requireSafe(
	ctx context.Context, op ledger.Op, slippageBps int32, quoted *big.Int, unsigned []byte, pot string,
) error {
	input, output := f.mints(op.Side, op.Asset)
	terms, err := f.Jupiter.DecodeSwap(unsigned)
	if err != nil {
		return errs.WrapCode(err, errs.Conflict, contract.SwapFailed, "decode swap")
	}
	isOurs := terms.Owner == pot && terms.OutputOwner == pot &&
		terms.InputMint == input && terms.OutputMint == output
	if !isOurs || terms.InputAmount.Cmp(inputOf(op).Big()) != 0 {
		return errs.NewCode(errs.Conflict, contract.SwapFailed, "jupiter built a different swap")
	}
	prices, err := f.listedPrices(ctx, f.UoW, []string{op.Asset})
	if err != nil {
		return err
	}
	price, isListed := prices[op.Asset]
	if !isListed {
		return errs.NewCode(errs.Conflict, contract.SwapFailed, "the stock is no longer listed")
	}
	atMarket := price.ValueOf(terms.InputAmount)
	if op.Side == ledger.Buy {
		atMarket = price.UnitsFor(terms.InputAmount)
	}
	if terms.MinOutput.Cmp(domain.MinOutput(quoted, atMarket, slippageBps)) < 0 {
		return errs.NewCode(errs.Conflict, contract.PriceMoved, "the swap may pay out too little")
	}
	return nil
}

func (swapFlow) Submitted(ctx context.Context, tx *db.Tx, op ledger.Op, signature string) error {
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.TradeSubmitted{
		Trade: tradeOf(op), Signature: signature,
	})
}

func (f swapFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, landing ledger.Landing) error {
	fill, err := f.fillOf(ctx, tx, op, landing)
	if err != nil {
		return err
	}
	if fill.IsExpected(inputOf(op).Big()) {
		_, err = f.settle(ctx, tx, op, fill)
		return err
	}
	isMoved, err := f.Money.Store.Move(ctx, tx, op.ID, op.Status, ledger.Stuck, nil)
	if err != nil || !isMoved {
		return err
	}
	_, err = f.Lifecycle.Pause(ctx, tx, op.CabalID, cabal.PausedByStuckSwap)
	return err
}

func (f swapFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, result ledger.ChainResult) error {
	_, err := f.fail(ctx, tx, op, failureCode(result))
	return err
}

func failureCode(result ledger.ChainResult) errs.Code {
	if result.Status == ledger.ChainFailed && strings.Contains(result.Reason, jupiter.SlippageExceeded) {
		return contract.PriceMoved
	}
	return contract.SwapFailed
}

func (a App) fillOf(ctx context.Context, tx *db.Tx, op ledger.Op, landing ledger.Landing) (domain.Fill, error) {
	pot, err := a.Wallets.Get(ctx, tx, identity.OfCabal(op.CabalID))
	if err != nil {
		return domain.Fill{}, err
	}
	var moves []domain.Move
	for _, delta := range landing.Deltas {
		if delta.Address == pot.Address {
			moves = append(moves, domain.Move{Mint: delta.Mint, Amount: delta.Amount.Big()})
		}
	}
	input, output := a.mints(op.Side, op.Asset)
	return domain.ReadFill(moves, input, output), nil
}

func (a App) settle(ctx context.Context, tx *db.Tx, op ledger.Op, fill domain.Fill) (bool, error) {
	isMoved, err := a.Money.Store.Move(ctx, tx, op.ID, op.Status, ledger.Confirmed, nil)
	if err != nil || !isMoved {
		return false, err
	}
	if err := a.postFill(ctx, tx, op, fill); err != nil {
		return false, err
	}
	err = emit(ctx, tx, op.CabalID, events.BySystem(), contract.TradeConfirmed{
		Trade: tradeOf(op), Spent: fill.Spent.String(), Received: fill.Received.String(),
	})
	if err != nil || !isTrade(op) {
		return err == nil, err
	}
	err = emit(ctx, tx, op.CabalID, events.BySystem(), contract.ProposalExecuted{
		ProposalID: op.ProposalID, CabalID: op.CabalID, SwapID: op.ID,
	})
	return err == nil, err
}

func (a App) postFill(ctx context.Context, tx *db.Tx, op ledger.Op, fill domain.Fill) error {
	input, output := a.mints(op.Side, op.Asset)
	spent, received := ledger.AmountFromBig(fill.Spent), ledger.AmountFromBig(fill.Received)
	p := newPosting(op)
	p.add(ledger.External, input, spent)
	kind, proceeds := ledger.CashOutSell, ledger.CashOut
	if isTrade(op) {
		kind, proceeds = ledger.SwapFill, ledger.Treasury
		p.add(ledger.Venue, input, inputOf(op).Neg())
		p.add(ledger.Treasury, input, inputOf(op).Sub(spent))
	} else {
		fromSlice := spent
		if spent.Cmp(inputOf(op)) > 0 {
			fromSlice = inputOf(op)
		}
		p.add(ledger.CashOut, input, fromSlice.Neg())
		p.add(ledger.Treasury, input, fromSlice.Sub(spent))
	}
	p.receive(proceeds, output, received)
	for _, stray := range fill.Strays {
		p.receive(ledger.Treasury, stray.Mint, ledger.AmountFromBig(stray.Amount))
	}
	return p.post(ctx, tx, a.Money.Store, kind)
}

func (a App) fail(ctx context.Context, tx *db.Tx, op ledger.Op, code errs.Code) (bool, error) {
	isMoved, err := a.Money.Store.Move(ctx, tx, op.ID, op.Status, ledger.Failed, domain.SwapDetail{Code: code})
	if err != nil || !isMoved {
		return false, err
	}
	if isTrade(op) {
		input, _ := a.mints(op.Side, op.Asset)
		p := newPosting(op)
		p.add(ledger.Venue, input, inputOf(op).Neg())
		p.add(ledger.Treasury, input, inputOf(op))
		if err := p.post(ctx, tx, a.Money.Store, ledger.SwapRelease); err != nil {
			return false, err
		}
	}
	err = emit(ctx, tx, op.CabalID, events.BySystem(), contract.TradeFailed{Trade: tradeOf(op), Code: code})
	return err == nil, err
}

func (a App) abandon(ctx context.Context, opID uuid.UUID, code errs.Code) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		op, err := a.lockedOp(ctx, tx, opID)
		if err != nil || op.Status != ledger.Created && op.Status != ledger.Signing {
			return err
		}
		_, err = a.fail(ctx, tx, op, code)
		return err
	})
}
