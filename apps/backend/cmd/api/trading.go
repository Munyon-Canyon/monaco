package main

import (
	"context"
	"log/slog"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	identitycontract "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledgercontract "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	marketcontract "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

const usdcMint = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"

func newTrading(uow *db.UnitOfWork, people identity.Module, log *slog.Logger) trading.Module {
	var missing unbuiltTrading
	stocks := market.New(market.Deps{UoW: uow, Log: log, Now: time.Now})
	book := ledger.New(uow, missing, time.Now)
	return trading.New(app.App{
		UoW: uow,
		Money: app.Money{
			Store: book.Store, Reader: book.Reader, Cycle: book.Cycle, Chain: missing, USDCMint: usdcMint,
		},
		Proposals: missing,
		Cabals:    missing,
		Assets:    stocks.Assets,
		Prices:    stocks.Prices,
		Mints:     missing,
		TopUps:    missing,
		Signer:    missing,
		Jupiter:   unbuiltJupiter{},
		Wallets:   people.Wallets,
		People:    people.Users,
		Log:       log,
		Now:       time.Now,
	}, people.Authenticate)
}

type unbuiltTrading struct{}

func (unbuiltTrading) ForExecution(context.Context, *db.Tx, uuid.UUID) (app.Proposal, error) {
	return app.Proposal{}, notBuilt("governance")
}

func (unbuiltTrading) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuiltTrading) IsPaused(context.Context, db.Querier, uuid.UUID) (bool, error) {
	return true, notBuilt("cabal")
}

func (unbuiltTrading) IsActive(context.Context, db.Querier, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuiltTrading) SlippageBps(context.Context, db.Querier, uuid.UUID) (int32, error) {
	return 0, notBuilt("cabal")
}

func (unbuiltTrading) PauseForStuckSwap(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("cabal")
}

func (unbuiltTrading) ByMint(context.Context, db.Querier, string) (marketcontract.Asset, error) {
	return marketcontract.Asset{}, notBuilt("the market lookup by mint")
}

func (unbuiltTrading) EnsureRent(context.Context, string) error { return notBuilt("funding") }

func (unbuiltTrading) SignSwap(
	context.Context, identitycontract.Wallet, []byte,
) (ledgercontract.SignedTx, error) {
	return ledgercontract.SignedTx{}, notBuilt("the swap signer")
}

func (unbuiltTrading) Broadcast(context.Context, []byte) error { return notBuilt("the Solana client") }

func (unbuiltTrading) FinalizedHead(context.Context) (ledgercontract.FinalizedHead, error) {
	return ledgercontract.FinalizedHead{}, notBuilt("the Solana client")
}

func (unbuiltTrading) Status(context.Context, string, int64) (ledgercontract.Sighting, error) {
	return ledgercontract.Sighting{}, notBuilt("the Solana client")
}

type unbuiltJupiter struct{}

func (unbuiltJupiter) Quote(context.Context, jupiter.QuoteRequest) (jupiter.Quote, error) {
	return jupiter.Quote{}, notBuilt("the Jupiter client")
}

func (unbuiltJupiter) BuildSwap(context.Context, jupiter.Quote, string) ([]byte, error) {
	return nil, notBuilt("the Jupiter client")
}

func (unbuiltJupiter) DecodeSwap([]byte) (jupiter.SwapTerms, error) {
	return jupiter.SwapTerms{InputAmount: new(big.Int), MinOutput: new(big.Int)}, notBuilt("the Jupiter client")
}
