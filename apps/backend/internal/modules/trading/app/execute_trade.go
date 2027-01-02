package app

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type order struct {
	cabalID     uuid.UUID
	asset       market.Asset
	side        ledger.Side
	input       ledger.Amount
	maxTradeBps int32
}

type verdict struct {
	status ledger.OpStatus
	detail domain.SwapDetail
}

func (a App) ExecuteTrade(ctx context.Context, tx *db.Tx, event events.Event) error {
	passed, err := events.Decode[governance.ProposalPassed](event)
	if err != nil {
		return err
	}
	if err := a.Money.Store.LockCabal(ctx, tx, passed.CabalID); err != nil {
		return err
	}
	proposal, err := a.Proposals.ForExecution(ctx, tx, passed.ProposalID)
	if err != nil || proposal.Status != governance.Passed {
		return err
	}
	if proposal.CabalID != passed.CabalID {
		return errs.New(errs.InvalidInput, "the proposal belongs to another cabal")
	}
	asset, err := a.Assets.Asset(ctx, tx, proposal.AssetID)
	if err != nil {
		return err
	}
	judged, err := a.judge(ctx, tx, proposal, asset, a.Now())
	if err != nil {
		return err
	}
	request := ledger.OpenOp{
		Kind: ledger.OpSwap, Status: judged.status, RequestKey: "proposal:" + proposal.ID.String(),
		CabalID: proposal.CabalID, ProposalID: proposal.ID, Side: ledger.Side(proposal.Side), Asset: asset.Mint,
		Detail: judged.detail,
	}
	if proposal.Side == governance.Buy {
		request.Amount = ledger.NewAmount(proposal.Amount)
	} else {
		request.Units = ledger.NewAmount(proposal.Amount)
	}
	op, opening, err := a.Money.Store.Open(ctx, tx, request)
	if err != nil || opening == ledger.IsExisting {
		return err
	}
	return a.begin(ctx, tx, op, judged)
}

func (a App) resumeWaiting(ctx context.Context, opID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		op, err := a.lockedOp(ctx, tx, opID)
		if err != nil || op.Status != ledger.Waiting {
			return err
		}
		proposal, err := a.Proposals.ForExecution(ctx, tx, op.ProposalID)
		if err != nil {
			return err
		}
		if proposal.Status != governance.Passed {
			_, err = a.Money.Store.Move(ctx, tx, op.ID, ledger.Waiting, ledger.Failed,
				domain.SwapDetail{Code: contract.ProposalVoided})
			return err
		}
		asset, err := a.Assets.Asset(ctx, tx, proposal.AssetID)
		if err != nil {
			return err
		}
		judged, err := a.judge(ctx, tx, proposal, asset, op.CreatedAt)
		if err != nil || judged.status == ledger.Waiting {
			return err
		}
		isMoved, err := a.Money.Store.Move(ctx, tx, op.ID, ledger.Waiting, judged.status, judged.detail)
		if err != nil || !isMoved {
			return err
		}
		return a.begin(ctx, tx, op, judged)
	})
}

func (a App) judge(
	ctx context.Context, tx *db.Tx, proposal governance.Proposal, asset market.Asset, openedAt time.Time,
) (verdict, error) {
	detail := domain.SwapDetail{SlippageBps: proposal.SlippageBps, MaxTradeBps: proposal.MaxTradeBps}
	isBusy, err := a.isPotBusy(ctx, tx, proposal.CabalID)
	if err != nil || isBusy {
		return verdict{status: ledger.Waiting, detail: detail}, err
	}
	refusal, err := a.refusal(ctx, tx, order{
		proposal.CabalID, asset, ledger.Side(proposal.Side), ledger.NewAmount(proposal.Amount), proposal.MaxTradeBps,
	})
	switch {
	case err != nil:
		return verdict{}, err
	case refusal == contract.PriceUnavailable && !domain.IsPricingOverdue(openedAt, a.Now()):
		return verdict{status: ledger.Waiting, detail: detail}, nil
	case refusal != "":
		detail.Code = refusal
		return verdict{status: ledger.Blocked, detail: detail}, nil
	}
	detail.ReservedAt = a.Now()
	return verdict{status: ledger.Created, detail: detail}, nil
}

func (a App) isPotBusy(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (bool, error) {
	isLive, err := a.Money.Reader.HasLiveTrade(ctx, tx, cabalID)
	if err != nil || isLive {
		return isLive, err
	}
	err = a.eachOp(ctx, tx, ledger.OpCashOut, []ledger.OpStatus{ledger.Queued}, func(op ledger.Op) error {
		isLive = isLive || op.CabalID == cabalID
		return nil
	})
	return isLive, err
}

func (a App) refusal(ctx context.Context, tx *db.Tx, o order) (errs.Code, error) {
	isPaused, err := a.Cabals.IsPaused(ctx, tx, o.cabalID)
	if err != nil {
		return "", err
	}
	pot, err := a.Cabals.Cabal(ctx, tx, o.cabalID)
	if err != nil {
		return "", err
	}
	if isPaused || pot.Status != cabal.Active {
		return contract.CabalPaused, nil
	}
	if code := untradable(o.asset); code != "" {
		return code, nil
	}
	input, _ := a.mints(o.side, o.asset.Mint)
	held, err := a.Money.Reader.Balance(ctx, tx, ledger.Cabal(o.cabalID), ledger.Treasury, input)
	if err != nil {
		return "", err
	}
	if held.Cmp(o.input) < 0 {
		return contract.InsufficientFunds, nil
	}
	if !domain.IsCapped(o.maxTradeBps) {
		return "", nil
	}
	return a.capRefusal(ctx, tx, o, input)
}

func untradable(asset market.Asset) errs.Code {
	switch asset.Tradability {
	case market.Tradable:
		return ""
	case market.Paused:
		return contract.AssetPaused
	case market.Untradable:
		return contract.AssetUntradable
	}
	return contract.AssetUntradable
}

func (a App) capRefusal(ctx context.Context, tx *db.Tx, o order, input string) (errs.Code, error) {
	balances, err := a.Money.Reader.Balances(ctx, tx, ledger.Cabal(o.cabalID))
	if err != nil {
		return "", err
	}
	held := potHoldings(balances)
	mints := slices.DeleteFunc(slices.Collect(maps.Keys(held)), func(mint string) bool {
		return mint == a.Money.USDCMint
	})
	prices, err := a.listedPrices(ctx, tx, mints)
	if errs.CodeOf(err) == contract.PriceUnavailable {
		return contract.PriceUnavailable, nil
	}
	if err != nil {
		return "", err
	}
	pot := new(big.Int)
	for mint, price := range prices {
		if units := held[mint]; units != nil {
			pot.Add(pot, price.ValueOf(units))
		}
	}
	if domain.IsOverCap(prices[input].ValueOf(o.input.Big()), pot, o.maxTradeBps) {
		return contract.InsufficientFunds, nil
	}
	return "", nil
}

func potHoldings(balances []ledger.Balance) map[string]*big.Int {
	held := map[string]*big.Int{}
	for _, b := range balances {
		if b.Account != ledger.Treasury && b.Account != ledger.Venue {
			continue
		}
		if held[b.Asset] == nil {
			held[b.Asset] = new(big.Int)
		}
		held[b.Asset].Add(held[b.Asset], b.Amount.Big())
	}
	return held
}

func (a App) begin(ctx context.Context, tx *db.Tx, op ledger.Op, judged verdict) error {
	if judged.status == ledger.Created {
		return a.reserve(ctx, tx, op)
	}
	if judged.status != ledger.Blocked {
		return nil
	}
	if err := emit(ctx, tx, op.CabalID, events.BySystem(), contract.TradeBlocked{
		Trade: tradeOf(op), Code: judged.detail.Code,
	}); err != nil {
		return err
	}
	return emit(ctx, tx, op.CabalID, events.BySystem(), contract.ProposalExecutionBlocked{
		ProposalID: op.ProposalID, CabalID: op.CabalID, SwapID: op.ID, Code: judged.detail.Code,
	})
}

func (a App) reserve(ctx context.Context, tx *db.Tx, op ledger.Op) error {
	input, _ := a.mints(op.Side, op.Asset)
	p := newPosting(op)
	p.add(ledger.Treasury, input, inputOf(op).Neg())
	p.add(ledger.Venue, input, inputOf(op))
	return p.post(ctx, tx, a.Money.Store, ledger.SwapReserve)
}
