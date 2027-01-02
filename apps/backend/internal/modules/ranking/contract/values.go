package contract

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Values interface {
	CabalValue(ctx context.Context, q db.Querier, cabalID uuid.UUID) (micros *big.Int, err error)
	PersonValue(ctx context.Context, q db.Querier, userID uuid.UUID) (micros *big.Int, err error)
}
