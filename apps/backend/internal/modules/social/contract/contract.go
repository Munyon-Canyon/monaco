package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Follows interface {
	Following(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error)
}
