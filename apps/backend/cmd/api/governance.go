package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	marketapp "github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func governanceRoutes(
	uow *db.UnitOfWork,
	people identity.Module,
	groups cabal.Module,
	log *slog.Logger,
) map[string]http.Handler {
	neighbours := unbuiltNeighbours{}
	return governance.New(governance.Deps{
		App: app.App{
			UoW:     uow,
			Users:   people.Users,
			Cabals:  groups.Cabals,
			Members: groups.Members,
			Assets:  marketapp.Assets{},
			Prices:  marketapp.Prices{},
			Quotes:  neighbours,
			Swaps:   neighbours,
			Pots:    neighbours,
			Now:     time.Now,
		},
		Authenticate: people.Authenticate,
		Log:          log,
	}).Routes
}

type unbuiltNeighbours struct{}

func (unbuiltNeighbours) Quote(context.Context, uuid.UUID, contract.Side, int64) (app.Quote, error) {
	return app.Quote{}, notBuilt("trading")
}

func (unbuiltNeighbours) HasLiveSwapFor(context.Context, *db.Tx, uuid.UUID) (bool, error) {
	return false, notBuilt("trading")
}

func (unbuiltNeighbours) LockCabal(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("treasury")
}

func (unbuiltNeighbours) Snapshot(context.Context, *db.Tx, uuid.UUID) (app.Pot, error) {
	return app.Pot{}, notBuilt("treasury")
}
