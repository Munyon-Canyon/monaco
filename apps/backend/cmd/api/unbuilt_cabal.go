package main

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type unbuiltCabal struct{}

func (unbuiltCabal) FindOrCreatePotWallet(context.Context, string) (auth.Wallet, error) {
	return auth.Wallet{}, notBuilt("the Privy client")
}

func (unbuiltCabal) LockUser(context.Context, *db.Tx, uuid.UUID) error { return notBuilt("treasury") }

func (unbuiltCabal) Stake(context.Context, *db.Tx, uuid.UUID, uuid.UUID) (app.Stake, error) {
	return app.Stake{}, notBuilt("treasury")
}

func (unbuiltCabal) IsOn(context.Context, db.Querier) (bool, error) {
	return false, notBuilt("the global pause setting")
}

func (unbuiltCabal) Set(context.Context, *db.Tx, bool, uuid.UUID) (bool, error) {
	return false, notBuilt("the global pause setting")
}
