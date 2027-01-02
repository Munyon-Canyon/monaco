package main

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	identityapp "github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func newRanking(uow *db.UnitOfWork, people identity.Module, log *slog.Logger) ranking.Module {
	return ranking.New(ranking.Deps{
		UoW: uow, Sessions: identityapp.App{UoW: uow, Privy: unbuilt{}}, People: people.Users, Blocks: people.Blocks,
		Cabals: unbuiltForRanking{}, Members: unbuiltForRanking{}, Follows: unbuiltForRanking{}, Log: log,
	})
}

type unbuiltForRanking struct{}

func (unbuiltForRanking) Banned(context.Context, db.Querier) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForRanking) Cabals(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]app.CabalCard, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForRanking) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuiltForRanking) Members(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForRanking) Following(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("social")
}
