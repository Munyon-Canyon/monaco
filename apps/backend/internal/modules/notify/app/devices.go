package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) RegisterDevice(
	ctx context.Context, userID uuid.UUID, token domain.DeviceToken, environment domain.Environment,
) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		return a.Devices.Register(ctx, tx, identity.Device{
			UserID: userID, Token: string(token), Environment: identity.APNSEnvironment(environment),
		})
	})
}

func (a App) RemoveDevice(ctx context.Context, userID uuid.UUID, token domain.DeviceToken) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		return a.Devices.RemoveOwn(ctx, tx, userID, string(token))
	})
}

func (a App) DisableDevices(ctx context.Context, event events.Envelope) error {
	deleted, err := events.Decode[identity.UserDeleted](event.Event)
	if err != nil {
		return err
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error { return a.Devices.DeleteFor(ctx, tx, deleted.UserID) })
}
