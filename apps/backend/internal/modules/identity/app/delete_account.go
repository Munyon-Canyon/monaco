package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Balances.LockUser(ctx, tx, userID); err != nil {
			return errs.Wrap(err, "lock balances")
		}
		holding, err := a.Balances.Holding(ctx, tx, userID)
		switch {
		case err != nil:
			return errs.Wrap(err, "read holding")
		case holding.HasShares() || holding.IsMoneyMoving:
			return errs.NewCode(
				errs.Conflict,
				contract.AccountHasPositions,
				"the person holds shares or money is moving",
			)
		case holding.HasCash():
			return errs.NewCode(errs.Conflict, contract.AccountHasBalance, "the person has cash")
		}
		deleted, err := store.New(tx).TombstoneUser(ctx, userID)
		if err != nil {
			return errs.Wrap(err, "tombstone user")
		}
		if deleted == 0 {
			return accountDeleted()
		}
		return emit(ctx, tx, userID, events.ByUser(userID), contract.UserDeleted{UserID: userID})
	})
}
