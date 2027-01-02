package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type GlobalPause interface {
	IsOn(ctx context.Context, q db.Querier) (bool, error)
	Set(ctx context.Context, tx *db.Tx, isOn bool, adminID uuid.UUID) (isChanged bool, err error)
}
