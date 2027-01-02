package main

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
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

func (unbuilt) LockUser(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("treasury")
}

func (unbuilt) Holding(context.Context, *db.Tx, uuid.UUID) (app.Holding, error) {
	return app.Holding{}, notBuilt("treasury")
}

func (unbuilt) Put(context.Context, string, string, []byte) error {
	return notBuilt("photo storage")
}

func (unbuilt) URL(key string) string { return key }

func (unbuilt) Send(context.Context, apns.Push) error { return notBuilt("the APNs client") }

func notBuilt(what string) error {
	return errs.New(errs.Unavailable, what+" is not built yet")
}
