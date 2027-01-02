package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identityapp "github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func governanceRoutes(uow *db.UnitOfWork, log *slog.Logger) map[string]http.Handler {
	neighbours := unbuiltNeighbours{}
	return governance.New(governance.Deps{
		App: app.App{
			UoW: uow, Users: identityapp.Users{Photos: unbuilt{}}, Cabals: neighbours, Members: neighbours,
			Assets: neighbours, Prices: neighbours, Quotes: neighbours, Swaps: neighbours, Pots: neighbours,
			Now: time.Now,
		},
		Authenticate: identityapp.App{UoW: uow, Privy: unbuilt{}}.Authenticate,
		Log:          log,
	}).Routes
}

type unbuiltNeighbours struct{}

func (unbuiltNeighbours) Rules(context.Context, db.Querier, uuid.UUID) (app.Rules, error) {
	return app.Rules{}, notBuilt("cabal")
}

func (unbuiltNeighbours) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuiltNeighbours) VoterSet(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltNeighbours) Asset(context.Context, db.Querier, uuid.UUID) (app.Asset, error) {
	return app.Asset{}, notBuilt("market")
}

func (unbuiltNeighbours) Tradable(context.Context, db.Querier, uuid.UUID) (app.Tradability, error) {
	return "", notBuilt("market")
}

func (unbuiltNeighbours) Latest(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]app.Price, error) {
	return nil, notBuilt("market")
}

func (unbuiltNeighbours) Quote(context.Context, uuid.UUID, contract.Side, int64) (app.Quote, error) {
	return app.Quote{}, notBuilt("trading")
}

func (unbuiltNeighbours) HasLiveSwap(context.Context, *db.Tx, uuid.UUID) (bool, error) {
	return false, notBuilt("trading")
}

func (unbuiltNeighbours) LockCabal(context.Context, *db.Tx, uuid.UUID) error {
	return notBuilt("treasury")
}

func (unbuiltNeighbours) Snapshot(context.Context, *db.Tx, uuid.UUID) (app.Pot, error) {
	return app.Pot{}, notBuilt("treasury")
}
