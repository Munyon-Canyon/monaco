package app

import (
	"context"
	"slices"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) NotificationPreferences(ctx context.Context, userID uuid.UUID) (domain.Switches, error) {
	off, err := a.Users.PushOff(ctx, a.UoW, []uuid.UUID{userID})
	if err != nil {
		return nil, err
	}
	switches := domain.Switches{}
	for _, kind := range domain.Kinds() {
		switches[kind] = !slices.Contains(off[userID], identity.PushKind(kind))
	}
	return switches, nil
}

func (a App) SetNotificationPreferences(ctx context.Context, userID uuid.UUID, switches domain.Switches) error {
	if !a.Changes.take(userID) {
		return errs.New(errs.RateLimited, "too many preference changes in an hour")
	}
	var off []identity.PushKind
	for _, kind := range domain.Kinds() {
		if !switches[kind] {
			off = append(off, identity.PushKind(kind))
		}
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error { return a.Users.SetPushOff(ctx, tx, userID, off) })
}
