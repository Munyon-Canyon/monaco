package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type AdminOrder struct {
	OperatorID uuid.UUID
	Handle     string
	Reason     string
}

func (a App) GrantAdmin(ctx context.Context, order AdminOrder) error {
	return a.setAdmin(ctx, order, "admin_grant", true)
}

func (a App) RevokeAdmin(ctx context.Context, order AdminOrder) error {
	return a.setAdmin(ctx, order, "admin_revoke", false)
}

func (a App) setAdmin(ctx context.Context, order AdminOrder, action string, isAdmin bool) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		person, err := a.Users.ByHandle(ctx, tx, order.Handle)
		if err != nil {
			return errs.Wrap(err, "find "+order.Handle)
		}
		if err := tx.Lock(ctx, db.UserLock, person.ID); err != nil {
			return err
		}
		reason, err := a.authorizeAdminChange(ctx, tx, order, isAdmin && person.ID == order.OperatorID)
		if err != nil {
			return err
		}
		wasAdmin, err := a.Users.IsAdmin(ctx, tx, person.ID)
		if err != nil || wasAdmin == isAdmin {
			return err
		}
		if err := a.Users.SetAdmin(ctx, tx, person.ID, isAdmin); err != nil {
			return err
		}
		return record(ctx, tx, order.OperatorID, events.AdminAction{
			Action: action, TargetType: "user", TargetID: person.ID.String(), Reason: reason,
		})
	})
}

func (a App) authorizeAdminChange(
	ctx context.Context, tx *db.Tx, order AdminOrder, isSelfGrant bool,
) (string, error) {
	hasAdmin, err := a.Users.HasAdmin(ctx, tx)
	if err != nil {
		return "", err
	}
	if isSelfGrant && !hasAdmin {
		return requireReason(order.Reason)
	}
	return a.authorize(ctx, tx, order.OperatorID, order.Reason)
}
