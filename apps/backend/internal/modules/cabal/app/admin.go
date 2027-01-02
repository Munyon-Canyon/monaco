package app

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type AdminOrder struct {
	AdminID uuid.UUID
	CabalID uuid.UUID
	Reason  string
}

func (a App) PauseCabal(ctx context.Context, order AdminOrder) error {
	return a.orderCabal(ctx, order, "cabal_pause", func(tx *db.Tx, reason string) error {
		isNew, err := pause(ctx, tx, events.ByAdmin(order.AdminID), store.PauseCabalParams{
			ID: order.CabalID, Reason: store.PauseReasonOps,
			PausedBy:  pgtype.UUID{Bytes: order.AdminID, Valid: true},
			PauseNote: pgtype.Text{String: reason, Valid: true},
		})
		if err == nil && !isNew {
			return alreadyPaused()
		}
		return err
	})
}

func (a App) ResumeCabal(ctx context.Context, order AdminOrder) error {
	return a.orderCabal(ctx, order, "cabal_resume", func(tx *db.Tx, _ string) error {
		isCleared, err := clearPause(ctx, tx, events.ByAdmin(order.AdminID), order.CabalID,
			store.PauseReasonOps, store.PauseReasonSwapStuck)
		if err == nil && !isCleared {
			return noOpsPause()
		}
		return err
	})
}

func (a App) BanCabal(ctx context.Context, order AdminOrder) error {
	return a.orderCabal(ctx, order, "cabal_ban", func(tx *db.Tx, _ string) error {
		banned, err := store.New(tx).BanCabal(ctx, order.CabalID)
		if err != nil {
			return errs.Wrap(err, "ban cabal")
		}
		if banned == 0 {
			return errs.NewCode(errs.Conflict, contract.CabalNotActive, "the cabal is already banned")
		}
		return emit(
			ctx,
			tx,
			order.CabalID,
			events.ByAdmin(order.AdminID),
			contract.CabalWasBanned{CabalID: order.CabalID},
		)
	})
}

func (a App) PauseAll(ctx context.Context, order AdminOrder) error {
	return a.setGlobalPause(ctx, order, "pause_all", true, alreadyPaused())
}

func (a App) ResumeAll(ctx context.Context, order AdminOrder) error {
	return a.setGlobalPause(ctx, order, "resume_all", false, noOpsPause())
}

func (a App) setGlobalPause(ctx context.Context, order AdminOrder, action string, isOn bool, unchanged error) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		reason, err := a.authorize(ctx, tx, order)
		if err != nil {
			return err
		}
		isChanged, err := a.GlobalPause.Set(ctx, tx, isOn, order.AdminID)
		if err != nil {
			return errs.Wrap(err, "set the global pause")
		}
		if !isChanged {
			return unchanged
		}
		return emitAbout(ctx, tx, order.AdminID, events.AdminAction{
			Action: action, TargetType: "setting", TargetID: "global_pause", Reason: reason,
		})
	})
}

func (a App) orderCabal(
	ctx context.Context, order AdminOrder, action string, run func(tx *db.Tx, reason string) error,
) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		reason, err := a.authorize(ctx, tx, order)
		if err != nil {
			return err
		}
		if err := lockMoney(ctx, tx, order.CabalID); err != nil {
			return err
		}
		if err := run(tx, reason); err != nil {
			return err
		}
		return emitAbout(ctx, tx, order.AdminID, events.AdminAction{
			Action: action, TargetType: "cabal", TargetID: order.CabalID.String(), Reason: reason,
		})
	})
}

func (a App) authorize(ctx context.Context, tx *db.Tx, order AdminOrder) (reason string, err error) {
	isAdmin, err := a.Admins.IsAdmin(ctx, tx, order.AdminID)
	if err != nil {
		return "", err
	}
	if !isAdmin {
		return "", errs.NewCode(errs.Forbidden, identity.AdminForbidden, "only an admin may do this")
	}
	reason = strings.TrimSpace(order.Reason)
	if reason == "" {
		return "", errs.NewCode(errs.InvalidInput, identity.ReasonRequired, "an admin action needs a reason")
	}
	return reason, nil
}

func emitAbout(ctx context.Context, tx *db.Tx, adminID uuid.UUID, action events.AdminAction) error {
	event, err := events.New(action.TargetID, events.ByAdmin(adminID), action)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func alreadyPaused() error {
	return errs.NewCode(errs.Conflict, contract.AlreadyPaused, "an operator already paused it")
}

func noOpsPause() error {
	return errs.NewCode(errs.Conflict, contract.NoOpsPause, "no operator pause to lift")
}
