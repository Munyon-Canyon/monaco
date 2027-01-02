package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Devices struct{}

func (Devices) Register(ctx context.Context, tx *db.Tx, device contract.Device) error {
	return errs.Wrap(store.New(tx).UpsertDevice(ctx, store.UpsertDeviceParams{
		UserID: device.UserID, Token: device.Token, Environment: store.ApnsEnvironment(device.Environment),
	}), "register device")
}

func (Devices) Remove(ctx context.Context, tx *db.Tx, token string) error {
	_, err := store.New(tx).DeleteDevice(ctx, token)
	return errs.Wrap(err, "remove device")
}

func (Devices) RemoveOwn(ctx context.Context, tx *db.Tx, userID uuid.UUID, token string) error {
	_, err := store.New(tx).DeleteOwnDevice(ctx, store.DeleteOwnDeviceParams{Token: token, UserID: userID})
	return errs.Wrap(err, "remove own device")
}

func (Devices) TokensOf(ctx context.Context, q db.Querier, userIDs []uuid.UUID) ([]contract.Device, error) {
	rows, err := store.New(q).ListDevices(ctx, userIDs)
	if err != nil {
		return nil, errs.Wrap(err, "list devices")
	}
	devices := make([]contract.Device, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, contract.Device{
			UserID: row.UserID, Token: row.Token, Environment: contract.APNSEnvironment(row.Environment),
		})
	}
	return devices, nil
}

func (Devices) DeleteFor(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	_, err := store.New(tx).DeleteUserDevices(ctx, userID)
	return errs.Wrap(err, "delete devices")
}
