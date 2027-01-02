package main

import (
	"context"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type unbuilt struct{}

func (unbuilt) VerifyToken(context.Context, string) (string, error) {
	return "", notBuilt("the Privy client")
}

func (unbuilt) LoginMethods(context.Context, string) ([]auth.LoginMethod, error) {
	return nil, notBuilt("the Privy client")
}

func (unbuilt) FindOrCreateWallet(context.Context, string) (auth.Wallet, error) {
	return auth.Wallet{}, notBuilt("the Privy client")
}

func (unbuilt) Put(context.Context, string, string, []byte) error {
	return notBuilt("photo storage")
}

func (unbuilt) Send(context.Context, apns.Push) error { return notBuilt("the APNs client") }

func (unbuilt) URL(key string) string { return key }

func (unbuilt) Status(context.Context, db.Querier, uuid.UUID) (app.CabalStatus, error) {
	return app.CabalStatus{}, notBuilt("cabal")
}

func (unbuilt) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuilt) WindingDown(context.Context, db.Querier) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuilt) MarkWoundDown(context.Context, *db.Tx, uuid.UUID) error { return notBuilt("cabal") }

func (unbuilt) ByMint(context.Context, db.Querier, []string) ([]market.Asset, error) {
	return nil, notBuilt("the catalog lookup by mint")
}

func (unbuilt) Sign(context.Context, app.Transfer) (ledger.SignedTx, error) {
	return ledger.SignedTx{}, notBuilt("the transfer signer")
}

func (unbuilt) TokenBalance(context.Context, string, string) (ledger.Amount, error) {
	return ledger.Amount{}, notBuilt("the Solana client")
}

func (unbuilt) EnsureRent(context.Context, string) error { return notBuilt("funding") }

type unbuiltChain struct{}

func (unbuiltChain) Broadcast(context.Context, []byte) error { return notBuilt("the Solana client") }

func (unbuiltChain) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	return ledger.FinalizedHead{}, notBuilt("the Solana client")
}

func (unbuiltChain) Status(context.Context, string, int64) (ledger.Sighting, error) {
	return ledger.Sighting{}, notBuilt("the Solana client")
}

func notBuilt(what string) error {
	return errs.New(errs.Unavailable, what+" is not built yet")
}
