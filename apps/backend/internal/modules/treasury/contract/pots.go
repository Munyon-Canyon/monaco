package contract

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type PotSnapshot struct {
	Treasury    map[string]*big.Int
	Venue       map[string]*big.Int
	TotalShares *big.Int
	Value       *big.Int
	PricedAt    time.Time
	IsPriced    bool
}

type Pots interface {
	LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
	Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (PotSnapshot, error)
}
