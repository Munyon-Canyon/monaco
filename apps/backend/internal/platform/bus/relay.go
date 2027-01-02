package bus

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

const (
	pageSize      = 100
	publishWithin = 30 * time.Second
)

type relay struct {
	uow *db.UnitOfWork
	js  jetstream.JetStream
}

func (r relay) publishAll(ctx context.Context) error {
	for {
		page, err := sqlc.New(r.uow).ListUnpublishedEvents(ctx, pageSize)
		if err != nil {
			return errs.Wrap(err, "list unpublished events")
		}
		if err := r.publishPage(ctx, page); err != nil || len(page) < pageSize {
			return err
		}
	}
}

func (r relay) publishPage(ctx context.Context, page []sqlc.ListUnpublishedEventsRow) error {
	var sent sqlc.MarkEventsPublishedParams
	var failed []error
	publishing, cancel := context.WithTimeout(ctx, publishWithin)
	defer cancel()
	for _, row := range page {
		if err := r.publish(publishing, envelopeOf(row.Event), row.Revision); err != nil {
			failed = append(failed, err)
			continue
		}
		if err := faultpoint.Hit(ctx, faultpoint.AfterPublish); err != nil {
			return err
		}
		sent.Ids, sent.Revisions = append(sent.Ids, row.Event.ID), append(sent.Revisions, row.Revision)
	}
	if len(sent.Ids) > 0 {
		_, err := sqlc.New(r.uow).MarkEventsPublished(ctx, sent)
		failed = append(failed, errs.Wrap(err, "mark events published"))
	}
	return errors.Join(failed...)
}

func (r relay) publish(ctx context.Context, event events.Envelope, revision string) error {
	body, err := json.Marshal(event)
	if err != nil {
		return errs.Wrap(err, "encode event "+event.ID.String())
	}
	_, err = r.js.Publish(ctx, subjectOf(event.Type), body, jetstream.WithMsgID(event.ID.String()+"."+revision))
	return errs.Wrap(err, "publish event "+event.ID.String())
}

func subjectOf(eventType string) string { return subjectPrefix + eventType }

func envelopeOf(row sqlc.Event) events.Envelope {
	return events.Envelope{
		ID: row.ID, OccurredAt: row.OccurredAt, Event: events.Event{
			Type: row.Type, Version: row.Version, Subject: row.Subject, Payload: row.Payload,
			Actor: events.Actor{Kind: events.ActorKind(row.ActorKind), ID: uuid.UUID(row.ActorID.Bytes)},
		},
	}
}
