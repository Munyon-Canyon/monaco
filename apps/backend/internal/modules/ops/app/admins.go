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
		isFirstAdmin := isAdmin && person.ID == order.OperatorID
		if !isFirstAdmin {
			if _, err := a.authorize(ctx, tx, order.OperatorID, order.Reason); err != nil {
				return err
			}
		}
		reason, err := requireReason(order.Reason)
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
