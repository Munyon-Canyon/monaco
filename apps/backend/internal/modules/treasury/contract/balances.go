package contract

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Holding struct {
	Cash             *big.Int
	Shares           map[uuid.UUID]*big.Int
	IsMoneyMoving    bool
	IsPotMoneyMoving bool
}

func (h Holding) HasCash() bool   { return h.Cash != nil && h.Cash.Sign() > 0 }
func (h Holding) HasShares() bool { return len(h.Shares) > 0 }

type Balances interface {
	LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error
	Holding(ctx context.Context, tx *db.Tx, userID uuid.UUID) (Holding, error)
}
