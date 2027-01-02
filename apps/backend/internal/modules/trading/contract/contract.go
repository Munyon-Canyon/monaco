package contract

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

type Quote struct {
	OutAmount *big.Int
	At        time.Time
}

type Swaps interface {
	HasLiveSwapFor(ctx context.Context, tx *db.Tx, proposalID uuid.UUID) (bool, error)
}

type Card struct {
	Side     Side
	Spent    *big.Int
	Received *big.Int
}

type Trades interface {
	Cards(ctx context.Context, q db.Querier, swapIDs []uuid.UUID) (map[uuid.UUID]Card, error)
}

type Quotes interface {
	Quote(ctx context.Context, mint string, side Side, amount *big.Int) (Quote, error)
}
