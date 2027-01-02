package app

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type notice struct {
	kind       domain.Kind
	sourceID   uuid.UUID
	recipients []uuid.UUID
	title      string
	body       string
}

func (a App) sendOnce(ctx context.Context, n notice) error {
	if err := a.queue(ctx, n); err != nil {
		return err
	}
	return a.sendPending(ctx, n.sourceID)
}

func (a App) queue(ctx context.Context, n notice) error {
	data, err := json.Marshal(map[string]string{"kind": string(n.kind)})
	if err != nil {
		return errs.Wrap(err, "encode push data")
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		off, err := a.Users.PushOff(ctx, tx, n.recipients)
		if err != nil {
			return err
		}
		listening := slices.DeleteFunc(slices.Clone(n.recipients), func(id uuid.UUID) bool {
			return slices.Contains(off[id], identity.PushKind(n.kind))
		})
		_, err = store.New(tx).InsertNotifications(ctx, store.InsertNotificationsParams{
			UserIds: listening, Kind: store.PushKind(n.kind), SourceID: n.sourceID,
			Title: n.title, Body: n.body, Data: data,
		})
		return errs.Wrap(err, "queue notifications")
	})
}

func (a App) sendPending(ctx context.Context, sourceID uuid.UUID) error {
	pending, err := store.New(a.UoW).ListPendingNotifications(ctx, sourceID)
	if err != nil {
		return errs.Wrap(err, "list pending notifications")
	}
	userIDs := make([]uuid.UUID, 0, len(pending))
	for _, row := range pending {
		userIDs = append(userIDs, row.UserID)
	}
	devices, err := a.Devices.TokensOf(ctx, a.UoW, userIDs)
	if err != nil {
		return err
	}
	phones := map[uuid.UUID][]identity.Device{}
	for _, device := range devices {
		phones[device.UserID] = append(phones[device.UserID], device)
	}
	for _, row := range pending {
		if err := a.send(ctx, row, phones[row.UserID]); err != nil {
			return err
		}
	}
	return nil
}

func (a App) send(ctx context.Context, row store.Notification, phones []identity.Device) error {
	isShown, failure := false, "the person has no phone registered"
	for _, phone := range phones {
		err := a.APNS.Send(ctx, apns.Push{
			Token: phone.Token, Environment: apns.Environment(phone.Environment), CollapseID: row.ID.String(),
			Title: row.Title, Body: row.Body, Data: row.Data,
		})
		if err == nil {
			isShown = true
			continue
		}
		code := errs.CodeOf(err)
		if code != apns.PhoneGone && code != apns.Rejected {
			return errs.Wrap(err, "send push")
		}
		failure = err.Error()
		if code == apns.Rejected {
			continue
		}
		if err := a.UoW.Do(
			ctx,
			func(tx *db.Tx) error { return a.Devices.RemoveOwn(ctx, tx, row.UserID, phone.Token) },
		); err != nil {
			return err
		}
	}
	if isShown {
		return a.markSent(ctx, row)
	}
	_, err := store.New(a.UoW).
		MarkNotificationFailed(ctx, store.MarkNotificationFailedParams{ID: row.ID, Error: failure})
	return errs.Wrap(err, "mark notification failed")
}

func (a App) markSent(ctx context.Context, row store.Notification) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		marked, err := store.New(tx).MarkNotificationSent(ctx, row.ID)
		if err != nil {
			return errs.Wrap(err, "mark notification sent")
		}
		if marked == 0 {
			return nil
		}
		return emit(ctx, tx, row.UserID, contract.NotificationSent{
			NotificationID: row.ID, UserID: row.UserID, Kind: string(row.Kind),
		})
	})
}
