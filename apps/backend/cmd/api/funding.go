package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledgercontract "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func newFunding(
	uow *db.UnitOfWork, usdc string, book ledger.Module, people identity.Module, cabals cabal.Module, log *slog.Logger,
) funding.Module {
	stocks := market.New(market.Deps{UoW: uow, Now: time.Now, Log: log})
	return funding.New(funding.Deps{
		UoW: uow, Authenticate: people.Authenticate, Ledger: book.Store, Reader: book.Reader,
		Cycle: book.Cycle, Wallets: people.Wallets, Chain: unbuiltFunding{}, Signer: unbuiltFunding{},
		Assets: stocks.Assets, Prices: stocks.Prices, Pauses: cabals.Lifecycle, USDC: usdc,
		WebhookSecret: os.Getenv("SOLANA_WEBHOOK_SECRET"), Log: log, Now: time.Now, Wait: wait,
	})
}

type unbuiltFunding struct{ unbuiltChain }

func (unbuiltFunding) TokenAccounts(context.Context, string) ([]app.TokenAccount, error) {
	return nil, notBuilt("the Solana client")
}

func (unbuiltFunding) TransactionsAfter(context.Context, string, string) ([]domain.Transaction, error) {
	return nil, notBuilt("the Solana client")
}

func (unbuiltFunding) Lamports(context.Context, string) (int64, error) {
	return 0, notBuilt("the Solana client")
}

func (unbuiltFunding) SignTransfer(context.Context, app.Transfer) (ledgercontract.SignedTx, error) {
	return ledgercontract.SignedTx{}, notBuilt("the relayer")
}

func (unbuiltFunding) SignTopUp(context.Context, string, int64) (ledgercontract.SignedTx, error) {
	return ledgercontract.SignedTx{}, notBuilt("the relayer")
}

func (unbuiltFunding) ReleaseSponsorship(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("the relayer")
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return errs.WrapCode(ctx.Err(), errs.Unavailable, errs.Unavailable, "wait")
	case <-time.After(d):
		return nil
	}
}
