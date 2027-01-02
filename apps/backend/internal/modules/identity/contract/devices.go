package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type APNSEnvironment string

const (
	APNSSandbox    APNSEnvironment = "sandbox"
	APNSProduction APNSEnvironment = "production"
)

type Device struct {
	UserID      uuid.UUID
	Token       string
	Environment APNSEnvironment
}

type Devices interface {
	Register(ctx context.Context, tx *db.Tx, device Device) error
	Remove(ctx context.Context, tx *db.Tx, token string) error
	RemoveOwn(ctx context.Context, tx *db.Tx, userID uuid.UUID, token string) error
	TokensOf(ctx context.Context, q db.Querier, userIDs []uuid.UUID) ([]Device, error)
	DeleteFor(ctx context.Context, tx *db.Tx, userID uuid.UUID) error
}
