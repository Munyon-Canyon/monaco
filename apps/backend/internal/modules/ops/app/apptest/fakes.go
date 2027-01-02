package apptest

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type People struct{}

func (People) SignUp(ctx context.Context, q db.Querier, handle string, isAdmin bool) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `INSERT INTO users (privy_user_id, handle, is_admin) VALUES ($1::text, $1, $2) RETURNING id`,
		handle, isAdmin).Scan(&id)
	return id, errs.Wrap(err, "sign up "+handle)
}

func (People) ByHandle(ctx context.Context, q db.Querier, handle string) (identity.Profile, error) {
	profile := identity.Profile{Handle: handle, Standing: identity.Active}
	err := q.QueryRow(ctx, `SELECT id FROM users WHERE handle = $1`, handle).Scan(&profile.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return profile, errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
	}
	return profile, errs.Wrap(err, "find person")
}

func (People) IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error) {
	var isAdmin bool
	err := q.QueryRow(ctx, `SELECT is_admin FROM users WHERE id = $1`, id).Scan(&isAdmin)
	return isAdmin, errs.Wrap(err, "read admin flag")
}

func (People) HasAdmin(ctx context.Context, q db.Querier) (bool, error) {
	var hasAdmin bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users WHERE is_admin)`).Scan(&hasAdmin)
	return hasAdmin, errs.Wrap(err, "look for an admin")
}

func (People) SetAdmin(ctx context.Context, tx *db.Tx, id uuid.UUID, isAdmin bool) error {
	_, err := tx.Exec(ctx, `UPDATE users SET is_admin = $2 WHERE id = $1`, id, isAdmin)
	return errs.Wrap(err, "set admin flag")
}

type Bus struct{ IsDown bool }

func (*Bus) Kill(ctx context.Context, q db.Querier, consumer, failure string) (domain.DeadLetterID, error) {
	id := domain.DeadLetterID{Consumer: consumer}
	event, err := sqlc.New(q).InsertEvent(ctx, sqlc.InsertEventParams{
		Type: "cashout.started", Version: 1, Subject: "cash-out", Payload: []byte("{}"), ActorKind: "system",
	})
	if err != nil {
		return id, errs.Wrap(err, "insert event")
	}
	id.EventID = event
	_, err = sqlc.New(q).InsertDeadDelivery(ctx, sqlc.InsertDeadDeliveryParams{
		Consumer: consumer, EventID: event, Attempts: 8, Error: failure,
	})
	return id, errs.Wrap(err, "insert dead delivery")
}

func (*Bus) ListOpen(ctx context.Context, q db.Querier) ([]app.DeadLetter, error) {
	rows, err := sqlc.New(q).
		ListDeadDeliveries(ctx, sqlc.ListDeadDeliveriesParams{DeadAfter: time.Time{}, MaxRows: 1000})
	letters := make([]app.DeadLetter, 0, len(rows))
	for _, row := range rows {
		letters = append(letters, letter(row))
	}
	return letters, errs.Wrap(err, "list dead deliveries")
}

func (*Bus) Find(ctx context.Context, q db.Querier, id domain.DeadLetterID) (app.DeadLetter, error) {
	row, err := sqlc.New(q).GetDelivery(ctx, sqlc.GetDeliveryParams{Consumer: id.Consumer, EventID: id.EventID})
	if errors.Is(err, pgx.ErrNoRows) {
		return app.DeadLetter{}, errs.New(errs.NotFound, "no such delivery")
	}
	return letter(row), errs.Wrap(err, "read delivery")
}

func (b *Bus) Redrive(ctx context.Context, tx *db.Tx, id domain.DeadLetterID) (bool, error) {
	if b.IsDown {
		return false, errs.New(errs.Unavailable, "the bus is down")
	}
	done, err := sqlc.New(tx).DeleteDeadDelivery(ctx, sqlc.DeleteDeadDeliveryParams{
		Consumer: id.Consumer, EventID: id.EventID,
	})
	return done == 1, errs.Wrap(err, "delete dead delivery")
}

func (*Bus) Discard(ctx context.Context, tx *db.Tx, id domain.DeadLetterID) (bool, error) {
	done, err := sqlc.New(tx).DiscardDeadDelivery(ctx, sqlc.DiscardDeadDeliveryParams{
		Consumer: id.Consumer, EventID: id.EventID,
	})
	return done == 1, errs.Wrap(err, "discard dead delivery")
}

func letter(row sqlc.EventDelivery) app.DeadLetter {
	return app.DeadLetter{
		ID:     domain.DeadLetterID{Consumer: row.Consumer, EventID: row.EventID},
		IsOpen: row.Status == sqlc.DeliveryStatusDead, Attempts: row.Attempts, Error: row.Error.String,
		DeadAt: row.DeadAt.Time,
	}
}

type PostHog struct {
	IsDown   bool
	Captures []app.Capture
}

func (p *PostHog) Capture(_ context.Context, capture app.Capture) error {
	if p.IsDown {
		return errs.New(errs.Unavailable, "PostHog is down")
	}
	p.Captures = append(p.Captures, capture)
	return nil
}
