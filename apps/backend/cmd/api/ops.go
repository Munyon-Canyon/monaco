package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func newOps(uow *db.UnitOfWork, people identity.Module, log *slog.Logger) ops.Module {
	return ops.New(ops.Deps{
		UoW: uow, Authenticate: people.Authenticate, Users: people.Users,
		DeadLetters: unbuiltBus{}, PostHog: unbuiltPostHog{}, Log: log, Now: time.Now,
	})
}

type unbuiltBus struct{}

func (unbuiltBus) ListOpen(context.Context, db.Querier) ([]app.DeadLetter, error) {
	return nil, notBuilt("the event bus")
}

func (unbuiltBus) Find(context.Context, db.Querier, domain.DeadLetterID) (app.DeadLetter, error) {
	return app.DeadLetter{}, notBuilt("the event bus")
}

func (unbuiltBus) Redrive(context.Context, *db.Tx, domain.DeadLetterID) (bool, error) {
	return false, notBuilt("the event bus")
}

func (unbuiltBus) Discard(context.Context, *db.Tx, domain.DeadLetterID) (bool, error) {
	return false, notBuilt("the event bus")
}

type unbuiltPostHog struct{}

func (unbuiltPostHog) Capture(context.Context, app.Capture) error {
	return notBuilt("the PostHog client")
}
