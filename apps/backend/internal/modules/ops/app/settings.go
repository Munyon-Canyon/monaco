package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Config struct {
	MinIOSBuild int64 `json:"min_ios_build"`
}

type MinBuildOrder struct {
	AdminID     uuid.UUID
	MinIOSBuild int64
	Reason      string
}

func (a App) GetConfig(ctx context.Context) (Config, error) {
	var config Config
	value, err := store.New(a.UoW).GetSetting(ctx, store.OpsSettingNameAppConfig)
	err = readSetting(value, err, &config)
	return config, err
}

func (a App) SetMinIOSBuild(ctx context.Context, order MinBuildOrder) error {
	if order.MinIOSBuild < 0 {
		return errs.New(errs.InvalidInput, "the minimum build is 0 or more")
	}
	after, err := json.Marshal(Config{MinIOSBuild: order.MinIOSBuild})
	if err != nil {
		return errs.Wrap(err, "encode app config")
	}
	unset, err := json.Marshal(Config{})
	if err != nil {
		return errs.Wrap(err, "encode app config")
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		reason, err := a.authorize(ctx, tx, order.AdminID, order.Reason)
		if err != nil {
			return err
		}
		if err := store.New(tx).InsertSettingIfUnset(ctx, store.InsertSettingIfUnsetParams{
			Name: store.OpsSettingNameAppConfig, Value: unset,
		}); err != nil {
			return errs.Wrap(err, "insert the default app config")
		}
		before, err := store.New(tx).LockSetting(ctx, store.OpsSettingNameAppConfig)
		if err != nil {
			return errs.Wrap(err, "lock app config")
		}
		isChanged, err := setSetting(ctx, tx, store.OpsSettingNameAppConfig, after, order.AdminID)
		if err != nil || !isChanged {
			return err
		}
		return record(ctx, tx, order.AdminID, events.AdminAction{
			Action: "app_config_set", TargetType: "setting", TargetID: string(store.OpsSettingNameAppConfig),
			Reason: reason, Before: before, After: after,
		})
	})
}

type GlobalPause struct{}

func (GlobalPause) IsOn(ctx context.Context, q db.Querier) (bool, error) {
	var isOn bool
	value, err := store.New(q).GetSetting(ctx, store.OpsSettingNameGlobalPause)
	err = readSetting(value, err, &isOn)
	return isOn, err
}

func (GlobalPause) Set(ctx context.Context, tx *db.Tx, isOn bool, adminID uuid.UUID) (bool, error) {
	if isOn {
		return setSetting(ctx, tx, store.OpsSettingNameGlobalPause, []byte("true"), adminID)
	}
	deleted, err := store.New(tx).DeleteSetting(ctx, store.OpsSettingNameGlobalPause)
	return deleted == 1, errs.Wrap(err, "lift the global pause")
}

func setSetting(
	ctx context.Context, tx *db.Tx, name store.OpsSettingName, value []byte, adminID uuid.UUID,
) (bool, error) {
	changed, err := store.New(tx).UpsertSetting(ctx, store.UpsertSettingParams{
		Name: name, Value: value, UpdatedBy: pgtype.UUID{Bytes: adminID, Valid: true},
	})
	return changed == 1, errs.Wrap(err, "write setting "+string(name))
}

func readSetting(value []byte, err error, into any) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return errs.Wrap(err, "read setting")
	}
	return errs.Wrap(json.Unmarshal(value, into), "decode setting")
}
