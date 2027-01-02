package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Blocks interface {
	Block(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (isNew bool, err error)
	Unblock(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (wasBlocked bool, err error)
	IsBlockedEither(ctx context.Context, q db.Querier, a, b uuid.UUID) (bool, error)
	BlockedEither(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error)
}
