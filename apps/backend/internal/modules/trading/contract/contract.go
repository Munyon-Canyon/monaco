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
	HasLiveSwap(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (bool, error)
}

type Quotes interface {
	Quote(ctx context.Context, mint string, side Side, amount *big.Int) (Quote, error)
}
