package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Users interface {
	Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]identity.Profile, error)
	Standing(ctx context.Context, q db.Querier, id uuid.UUID) (identity.Standing, error)
	IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error)
}

type Quote struct {
	OutAmount int64
	At        time.Time
}

type Quotes interface {
	Quote(ctx context.Context, assetID uuid.UUID, side contract.Side, amount int64) (Quote, error)
}

type Swaps interface {
	HasLiveSwapFor(ctx context.Context, tx *db.Tx, proposalID uuid.UUID) (bool, error)
}

type Pot struct {
	CashMicros  int64
	Units       map[uuid.UUID]int64
	ValueMicros int64
}

type Pots interface {
	LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
	Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (Pot, error)
}
