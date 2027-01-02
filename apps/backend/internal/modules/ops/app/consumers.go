package app

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Capture struct {
	ID         uuid.UUID
	Event      string
	DistinctID string
	At         time.Time
	Properties map[string]string
}

type PostHog interface {
	Capture(ctx context.Context, capture Capture) error
}

func (a App) AuditAdminAction(ctx context.Context, event events.Envelope) error {
	action, err := events.Decode[events.AdminAction](event.Event)
	if err != nil {
		return err
	}
	_, err = store.New(a.UoW).InsertAdminAction(ctx, store.InsertAdminActionParams{
		EventID: event.ID, ActorID: event.Actor.ID,
		Action: store.AdminActionKind(action.Action), TargetType: store.AdminTargetKind(action.TargetType),
		TargetID: action.TargetID, Reason: action.Reason, Before: action.Before, After: action.After,
		CreatedAt: event.OccurredAt,
	})
	return errs.Wrap(err, "insert admin action")
}

func (a App) ExportEvent(ctx context.Context, event events.Envelope) error {
	properties, err := domain.AnalyticsProperties(event.Payload)
	if err != nil {
		return err
	}
	distinctID := cmp.Or(properties[domain.UserIDKey], "system")
	if event.Actor.ID != uuid.Nil {
		distinctID = event.Actor.ID.String()
	}
	return errs.Wrap(a.PostHog.Capture(ctx, Capture{
		ID: event.ID, Event: event.Type, DistinctID: distinctID, At: event.OccurredAt, Properties: properties,
	}), "export event to PostHog")
}
