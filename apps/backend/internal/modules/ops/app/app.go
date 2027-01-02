package app

import (
	"context"
	"strings"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Operators interface {
	identity.Admins
	identity.AdminCensus
	ByHandle(ctx context.Context, q db.Querier, handle string) (identity.Profile, error)
}

type App struct {
	UoW         *db.UnitOfWork
	Users       Operators
	DeadLetters DeadLetters
	PostHog     PostHog
}

func (a App) authorize(ctx context.Context, q db.Querier, adminID uuid.UUID, rawReason string) (string, error) {
	isAdmin, err := a.Users.IsAdmin(ctx, q, adminID)
	if err != nil {
		return "", err
	}
	if !isAdmin {
		return "", errs.NewCode(errs.Forbidden, identity.AdminForbidden, "only an admin may do this")
	}
	return requireReason(rawReason)
}

func requireReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		return "", errs.NewCode(errs.InvalidInput, identity.ReasonRequired, "an admin action needs a reason")
	}
	return reason, nil
}

func record(ctx context.Context, tx *db.Tx, adminID uuid.UUID, action events.AdminAction) error {
	event, err := events.New(action.TargetID, events.ByAdmin(adminID), action)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}
