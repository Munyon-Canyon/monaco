package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Lifecycle struct{}

func (Lifecycle) Pause(ctx context.Context, tx *db.Tx, id uuid.UUID, reason contract.PauseReason) (bool, error) {
	if err := lockMoney(ctx, tx, id); err != nil {
		return false, err
	}
	return pause(ctx, tx, events.BySystem(), store.PauseCabalParams{ID: id, Reason: store.PauseReason(reason)})
}

func (Lifecycle) ClearPause(ctx context.Context, tx *db.Tx, id uuid.UUID, reason contract.PauseReason) (bool, error) {
	if err := lockMoney(ctx, tx, id); err != nil {
		return false, err
	}
	return clearPause(ctx, tx, events.BySystem(), id, store.PauseReason(reason))
}

func (Lifecycle) MarkWoundDown(ctx context.Context, tx *db.Tx, id uuid.UUID) (bool, error) {
	if err := lockMoney(ctx, tx, id); err != nil {
		return false, err
	}
	closed, err := store.New(tx).CloseCabal(ctx, id)
	if err != nil || closed == 0 {
		return false, errs.Wrap(err, "close cabal")
	}
	return true, emit(ctx, tx, id, events.BySystem(), contract.CabalWoundDown{CabalID: id})
}

func lockMoney(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error {
	if err := tx.Lock(ctx, db.CabalLock, cabalID); err != nil {
		return err
	}
	_, err := lockCabal(ctx, tx, cabalID)
	return err
}

func pause(ctx context.Context, tx *db.Tx, actor events.Actor, params store.PauseCabalParams) (bool, error) {
	paused, err := store.New(tx).PauseCabal(ctx, params)
	if err != nil || paused == 0 {
		return false, errs.Wrap(err, "pause cabal")
	}
	return true, emit(ctx, tx, params.ID, actor, contract.CabalPaused{
		CabalID: params.ID, Reason: contract.PauseReason(params.Reason),
	})
}

func clearPause(
	ctx context.Context, tx *db.Tx, actor events.Actor, id uuid.UUID, reasons ...store.PauseReason,
) (bool, error) {
	isCleared := false
	for _, reason := range reasons {
		cleared, err := store.New(tx).ClearCabalPause(ctx, store.ClearCabalPauseParams{ID: id, Reason: reason})
		if err != nil {
			return false, errs.Wrap(err, "clear pause")
		}
		isCleared = isCleared || cleared == 1
	}
	if !isCleared {
		return false, nil
	}
	cabal, err := lockCabal(ctx, tx, id)
	if err != nil {
		return false, err
	}
	return true, emit(ctx, tx, id, actor, contract.CabalResumed{
		CabalID: id, IsStillPaused: len(cabal.PauseReasons) > 0,
	})
}
