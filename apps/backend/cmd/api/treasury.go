package main

import (
	"log/slog"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func newTreasury(
	uow *db.UnitOfWork, usdc string, book ledger.Module, people identity.Module, cabals cabal.Module,
	rent app.Rent, log *slog.Logger,
) treasury.Module {
	stocks := market.New(market.Deps{UoW: uow, Log: log, Now: time.Now})
	return treasury.New(treasury.Deps{Authenticate: people.Authenticate, App: app.App{
		UoW:       uow,
		Store:     book.Store,
		Reader:    book.Reader,
		Cycle:     book.Cycle,
		Users:     people.Users,
		Wallets:   people.Wallets,
		Cabals:    cabals.Cabals,
		Members:   cabals.Members,
		Lifecycle: cabals.Lifecycle,
		WindDowns: unbuilt{},
		Catalog:   unbuilt{},
		Prices:    stocks.Prices,
		Transfers: unbuilt{},
		Rent:      rent,
		USDC:      usdc,
		Log:       log,
		Now:       time.Now,
	}})
}
