package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	funding "github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

const displaySlippageBps = 100

type Money struct {
	Store    ledger.Store
	Reader   ledger.Reader
	Cycle    ledger.Cycle
	Chain    ledger.Chain
	USDCMint string
}

type App struct {
	UoW       *db.UnitOfWork
	Money     Money
	Proposals governance.Proposals
	Cabals    cabal.Cabals
	Members   cabal.Members
	Lifecycle cabal.Lifecycle
	Assets    market.Assets
	Prices    market.Prices
	Catalog   market.Catalog
	TopUps    funding.TopUps
	Signer    Signer
	Jupiter   jupiter.SwapAPI
	Wallets   identity.Wallets
	People    identity.People
	Log       *slog.Logger
	Now       func() time.Time
}

type Swap struct {
	ID     uuid.UUID
	Status ledger.OpStatus
}

func (a App) HasLiveSwapFor(ctx context.Context, tx *db.Tx, proposalID uuid.UUID) (bool, error) {
	latest, isFound, err := a.Money.Reader.LatestSwapOf(ctx, tx, proposalID)
	live := []ledger.OpStatus{ledger.Created, ledger.Signing, ledger.Submitted, ledger.Stuck}
	return isFound && slices.Contains(live, latest.Status), err
}

func (a App) Cards(ctx context.Context, q db.Querier, swapIDs []uuid.UUID) (map[uuid.UUID]contract.Card, error) {
	cards := make(map[uuid.UUID]contract.Card, len(swapIDs))
	for _, id := range swapIDs {
		op, err := a.Money.Reader.Op(ctx, q, id)
		if err != nil {
			return nil, err
		}
		input, output := a.mints(op.Side, op.Asset)
		spent, err := a.Money.Reader.OpBalance(ctx, q, id, ledger.External, input)
		if err != nil {
			return nil, err
		}
		received, err := a.Money.Reader.OpBalance(ctx, q, id, ledger.External, output)
		if err != nil {
			return nil, err
		}
		cards[id] = contract.Card{Side: contract.Side(op.Side), Spent: spent.Big(), Received: received.Neg().Big()}
	}
	return cards, nil
}

func (a App) Quote(
	ctx context.Context, mint string, side contract.Side, amount *big.Int,
) (contract.Quote, error) {
	input, output := a.mints(ledger.Side(side), mint)
	quote, err := a.Jupiter.Quote(ctx, jupiter.QuoteRequest{
		InputMint: input, OutputMint: output, Amount: amount, SlippageBps: displaySlippageBps,
	})
	if err != nil {
		return contract.Quote{}, jupiterError(err, "quote for display")
	}
	return contract.Quote{OutAmount: quote.OutAmount, At: a.Now()}, nil
}

func (a App) mints(side ledger.Side, mint string) (input, output string) {
	if side == ledger.Buy {
		return a.Money.USDCMint, mint
	}
	return mint, a.Money.USDCMint
}

func inputOf(op ledger.Op) ledger.Amount {
	if op.Side == ledger.Buy {
		return op.Amount
	}
	return op.Units
}

func isTrade(op ledger.Op) bool { return op.ParentID == uuid.Nil }

func (a App) lockedOp(ctx context.Context, tx *db.Tx, opID uuid.UUID) (ledger.Op, error) {
	op, err := a.Money.Reader.Op(ctx, tx, opID)
	if err != nil {
		return ledger.Op{}, err
	}
	if err := a.Money.Store.LockCabal(ctx, tx, op.CabalID); err != nil {
		return ledger.Op{}, err
	}
	return a.Money.Reader.Op(ctx, tx, opID)
}

func detailOf(op ledger.Op) (domain.SwapDetail, error) {
	var detail domain.SwapDetail
	err := json.Unmarshal(op.Detail, &detail)
	return detail, errs.Wrap(err, "decode swap detail")
}

func tradeOf(op ledger.Op) contract.Trade {
	return contract.Trade{
		SwapID: op.ID, CabalID: op.CabalID, ProposalID: op.ProposalID, ParentID: op.ParentID,
		Asset: op.Asset, Side: contract.Side(op.Side),
	}
}

func emit(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(cabalID.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func jupiterError(err error, msg string) error {
	if class := errs.ClassOf(err); class == errs.Unavailable || class == errs.RateLimited {
		return errs.WrapCode(err, errs.Unavailable, contract.JupiterUnavailable, msg)
	}
	return errs.Wrap(err, msg)
}
