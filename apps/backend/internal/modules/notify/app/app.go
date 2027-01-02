package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type App struct {
	UoW     *db.UnitOfWork
	Users   identity.Users
	Devices identity.Devices
	APNS    apns.Client
	Changes *ChangeLimit
}

func emit(ctx context.Context, tx *db.Tx, userID uuid.UUID, payload events.Payload) error {
	event, err := events.New(userID.String(), events.BySystem(), payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return errs.Wrap(err, "record event")
}
