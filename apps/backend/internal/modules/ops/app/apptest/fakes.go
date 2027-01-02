package apptest

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type People struct{ identity.Users }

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

func Kill(ctx context.Context, q db.Querier, consumer, failure string) (domain.DeadLetterID, error) {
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
