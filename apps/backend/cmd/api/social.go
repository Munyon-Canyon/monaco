package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/social"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func newSocial(uow *db.UnitOfWork, people identity.Module, log *slog.Logger) social.Module {
	return social.New(social.Deps{
		UoW: uow, Authenticate: people.Authenticate,
		Users: people.Users, Blocks: people.Blocks,
		Cabals: unbuiltForSocial{}, Members: unbuiltForSocial{},
		Proposals: unbuiltProposalCards{}, Trades: unbuiltTradeCards{},
		Realtime: unbuiltForSocial{}, Reports: unbuiltForSocial{}, Log: log, Now: time.Now,
	})
}

type (
	unbuiltForSocial     struct{}
	unbuiltProposalCards struct{}
	unbuiltTradeCards    struct{}
)

func (unbuiltForSocial) Cabals(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]app.Cabal, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForSocial) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return false, notBuilt("cabal")
}

func (unbuiltForSocial) Members(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForSocial) CabalsOf(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return nil, notBuilt("cabal")
}

func (unbuiltForSocial) LastSeen(context.Context, db.Querier, uuid.UUID, uuid.UUID) (time.Time, bool, error) {
	return time.Time{}, false, notBuilt("cabal")
}

func (unbuiltForSocial) MarkSeen(context.Context, *db.Tx, uuid.UUID, uuid.UUID, time.Time) error {
	return notBuilt("cabal")
}

func (unbuiltForSocial) Publish(context.Context, string, string, json.RawMessage) error {
	return notBuilt("the Ably client")
}

func (unbuiltForSocial) Token(context.Context, uuid.UUID, []string) (json.RawMessage, error) {
	return nil, notBuilt("the Ably client")
}

func (unbuiltForSocial) Revoke(context.Context, uuid.UUID) error { return notBuilt("the Ably client") }

func (unbuiltForSocial) SetOpenReports(context.Context, int64) {}

func (unbuiltProposalCards) Cards(
	context.Context, db.Querier, []uuid.UUID, uuid.UUID,
) (map[uuid.UUID]app.ProposalCard, error) {
	return nil, notBuilt("governance")
}

func (unbuiltTradeCards) Cards(
	context.Context, db.Querier, []uuid.UUID,
) (map[uuid.UUID]app.TradeCard, error) {
	return nil, notBuilt("trading")
}
