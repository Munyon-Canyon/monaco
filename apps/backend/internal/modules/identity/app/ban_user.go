package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type AdminOrder struct {
	AdminID uuid.UUID
	UserID  uuid.UUID
	Reason  string
}

func (a App) BanUser(ctx context.Context, order AdminOrder) error {
	return a.changeStanding(ctx, order, "user_ban", contract.Banned, func(q *store.Queries, isBanned bool) error {
		if isBanned {
			return errs.NewCode(errs.Conflict, contract.AlreadyBanned, "the person is already banned")
		}
		_, err := q.BanUser(ctx, order.UserID)
		return errs.Wrap(err, "ban user")
	})
}

func (a App) UnbanUser(ctx context.Context, order AdminOrder) error {
	return a.changeStanding(ctx, order, "user_unban", contract.Active, func(q *store.Queries, isBanned bool) error {
		if !isBanned {
			return errs.NewCode(errs.Conflict, contract.NotBanned, "the person is not banned")
		}
		_, err := q.UnbanUser(ctx, order.UserID)
		return errs.Wrap(err, "unban user")
	})
}

func (a App) changeStanding(
	ctx context.Context, order AdminOrder, action string, standing contract.Standing,
	change func(q *store.Queries, isBanned bool) error,
) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		isAdmin, err := Users{}.IsAdmin(ctx, tx, order.AdminID)
		if err != nil {
			return err
		}
		if !isAdmin {
			return errs.NewCode(errs.Forbidden, contract.AdminForbidden, "only an admin may do this")
		}
		reason := strings.TrimSpace(order.Reason)
		if reason == "" {
			return errs.NewCode(errs.InvalidInput, contract.ReasonRequired, "an admin action needs a reason")
		}
		user, err := store.New(tx).LockUserRow(ctx, order.UserID)
		if errors.Is(err, pgx.ErrNoRows) || user.DeletedAt.Valid {
			return userNotFound()
		}
		if err != nil {
			return errs.Wrap(err, "lock user")
		}
		if err := change(store.New(tx), user.BannedAt.Valid); err != nil {
			return err
		}
		admin := events.ByAdmin(order.AdminID)
		if err := emit(ctx, tx, order.UserID, admin, contract.UserAccountStatusChanged{
			UserID: order.UserID, Standing: standing,
		}); err != nil {
			return err
		}
		return emit(ctx, tx, order.UserID, admin, events.AdminAction{
			Action: action, TargetType: "user", TargetID: order.UserID.String(), Reason: reason,
		})
	})
}
