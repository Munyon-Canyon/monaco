package main

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func newRanking(uow *db.UnitOfWork, people identity.Module, cabals cabal.Module, log *slog.Logger) ranking.Module {
	return ranking.New(ranking.Deps{
		UoW:          uow,
		Authenticate: people.Authenticate,
		People:       people.Users,
		Blocks:       people.Blocks,
		Banned:       unbuiltForRanking{},
		Cabals:       cabals.Cabals,
		Members:      cabals.Members,
		Follows:      unbuiltForRanking{},
		Log:          log,
	})
}

type unbuiltForRanking struct{}

func (unbuiltForRanking) Banned(context.Context, db.Querier) ([]uuid.UUID, error) {
	return nil, notBuilt("the list of banned cabals")
}

func (unbuiltForRanking) Following(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("social")
}
