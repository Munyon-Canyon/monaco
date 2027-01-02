package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) SendTestPush(ctx context.Context, userID uuid.UUID, rawKind string) error {
	kind, err := domain.ParseKind(rawKind)
	if err != nil {
		return err
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		standing, err := a.Users.Standing(ctx, tx, userID)
		if errs.CodeOf(err) == identity.UserNotFound || standing == identity.Deleted {
			return errs.New(errs.InvalidInput, "no such person to send a test push to")
		}
		if err != nil {
			return err
		}
		return emit(ctx, tx, userID, contract.TestRequested{UserID: userID, Kind: string(kind)})
	})
}

func (a App) Notify(ctx context.Context, event events.Envelope) error {
	test, err := events.Decode[contract.TestRequested](event.Event)
	if err != nil {
		return err
	}
	kind, err := domain.ParseKind(test.Kind)
	if err != nil {
		return err
	}
	return a.sendOnce(ctx, notice{
		kind: kind, sourceID: event.ID, recipients: []uuid.UUID{test.UserID},
		title: "Test notification", body: "Monaco can reach this phone.",
	})
}
