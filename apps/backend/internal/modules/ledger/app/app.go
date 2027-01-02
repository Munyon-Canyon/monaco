package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Ledger struct{}

func (Ledger) LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error {
	return tx.Lock(ctx, db.CabalLock, cabalID)
}

func (Ledger) LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	return tx.Lock(ctx, db.UserLock, userID)
}
