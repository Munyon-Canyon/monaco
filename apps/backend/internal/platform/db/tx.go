package db

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type LockClass string

const (
	CabalLock LockClass = "cabal"
	UserLock  LockClass = "user"
)

type lock struct {
	class LockClass
	id    uuid.UUID
}

type Tx struct {
	Querier
	locks []lock
}

func (t *Tx) Lock(ctx context.Context, class LockClass, id uuid.UUID) error {
	if t.Holds(class, id) {
		return nil
	}
	for _, held := range t.locks {
		if held.class == class {
			return errs.New(errs.Internal, "a transaction locks one "+string(class)+", and this one holds another")
		}
		if held.class == UserLock {
			return errs.New(errs.Internal, "lock the cabal before the user")
		}
	}
	const acquire = `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::uuid::text, 0))`
	if _, err := t.Exec(ctx, acquire, string(class), id); err != nil {
		return errs.Wrap(err, "lock "+string(class))
	}
	t.locks = append(t.locks, lock{class, id})
	return nil
}

func (t *Tx) Holds(class LockClass, id uuid.UUID) bool {
	return slices.Contains(t.locks, lock{class, id})
}

func (t *Tx) Emit(ctx context.Context, event events.Event) (uuid.UUID, error) {
	id, err := sqlc.New(t).InsertEvent(ctx, sqlc.InsertEventParams{
		Type:      event.Type,
		Version:   event.Version,
		Subject:   event.Subject,
		Payload:   event.Payload,
		ActorKind: sqlc.ActorKind(event.Actor.Kind),
		ActorID:   pgtype.UUID{Bytes: event.Actor.ID, Valid: event.Actor.ID != uuid.Nil},
	})
	return id, errs.Wrap(err, "emit "+event.Type)
}
