package bus

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
)

const (
	MaxAttempts = 8

	firstRetryAfter = time.Second
	retryGrowth     = 3
	handleWithin    = time.Minute
	pageSize        = 100
	deliverEvery    = 500 * time.Millisecond
	sweepEvery      = time.Hour
	keepFor         = 30 * 24 * time.Hour
)

type Bus struct {
	UoW *db.UnitOfWork
	Log *slog.Logger
	Now func() time.Time
}

func (b Bus) Jobs(consumers []Consumer) ([]poller.Job, error) {
	known := map[string]bool{}
	var names, types []string
	jobs := make([]poller.Job, 0, len(consumers)+2)
	for _, consumer := range consumers {
		if known[consumer.Name] || consumer.Name == "" || len(consumer.Events) == 0 {
			return nil, errs.New(errs.Internal, "consumer "+consumer.Name+" needs its own name and an event")
		}
		known[consumer.Name] = true
		for _, eventType := range consumer.Events {
			names, types = append(names, consumer.Name), append(types, eventType)
		}
		inbox := inbox{Bus: b, consumer: consumer, failed: map[uuid.UUID]failure{}}
		jobs = append(jobs, poller.Job{Name: "bus." + consumer.Name, Every: deliverEvery, Run: inbox.deliverAll})
	}
	return append(jobs,
		poller.Job{Name: "bus.publish", Every: deliverEvery, Run: func(ctx context.Context) error {
			return b.UoW.Do(ctx, func(tx *db.Tx) error {
				if err := sqlc.New(tx).LockPublishing(ctx); err != nil {
					return errs.Wrap(err, "lock publishing")
				}
				_, err := sqlc.New(tx).MarkDeliveredEventsPublished(ctx,
					sqlc.MarkDeliveredEventsPublishedParams{Consumers: names, Types: types})
				return errs.Wrap(err, "mark delivered events published")
			})
		}},
		poller.Job{Name: "bus.sweep", Every: sweepEvery, Run: func(ctx context.Context) error {
			_, err := sqlc.New(b.UoW).SweepPublishedEvents(ctx, b.Now().Add(-keepFor))
			return errs.Wrap(err, "sweep published events")
		}},
	), nil
}

type failure struct {
	attempts int32
	retryAt  time.Time
}

type inbox struct {
	Bus
	consumer Consumer
	failed   map[uuid.UUID]failure
}

func (i inbox) deliverAll(ctx context.Context) error {
	for {
		page, err := sqlc.New(i.UoW).ListUndeliveredEvents(ctx, sqlc.ListUndeliveredEventsParams{
			Types: i.consumer.Events, Consumer: i.consumer.Name, WaitingIds: i.waiting(), MaxRows: pageSize,
		})
		if err != nil {
			return errs.Wrap(err, "list undelivered events")
		}
		for _, row := range page {
			if err := i.deliver(ctx, envelopeOf(row)); err != nil {
				return err
			}
		}
		if len(page) < pageSize {
			return nil
		}
	}
}

func (i inbox) waiting() []uuid.UUID {
	ids := []uuid.UUID{}
	for id, failure := range i.failed {
		if failure.retryAt.After(i.Now()) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (i inbox) deliver(ctx context.Context, event events.Envelope) error {
	attempt := i.failed[event.ID].attempts + 1
	cause := poller.Safely(func() error {
		ctx, cancel := context.WithTimeout(ctx, handleWithin)
		defer cancel()
		return i.consumer.deliver(ctx, i.UoW, event, attempt)
	})
	if cause == nil {
		delete(i.failed, event.ID)
		return nil
	}
	if errors.Join(ctx.Err(), faultpoint.Alive(ctx)) != nil {
		return cause
	}
	log := i.Log.With(slog.String("consumer", i.consumer.Name), slog.String("event_id", event.ID.String()),
		slog.String("event_type", event.Type), slog.Int("attempt", int(attempt)), slog.Any("error", cause))
	if errs.IsRetryable(cause) && attempt < MaxAttempts {
		i.failed[event.ID] = failure{attempts: attempt, retryAt: i.Now().Add(retryAfter(attempt))}
		log.WarnContext(ctx, "delivery failed, will retry")
		return nil
	}
	if _, err := sqlc.New(i.UoW).InsertDeadDelivery(ctx, sqlc.InsertDeadDeliveryParams{
		Consumer: i.consumer.Name, EventID: event.ID, Attempts: attempt, Error: storable(cause),
	}); err != nil {
		return errs.Wrap(err, "record dead delivery")
	}
	delete(i.failed, event.ID)
	log.ErrorContext(ctx, "delivery is dead")
	return nil
}

func retryAfter(attempt int32) time.Duration {
	wait := firstRetryAfter
	for range attempt - 1 {
		wait *= retryGrowth
	}
	return wait
}

func storable(err error) string {
	return strings.ToValidUTF8(strings.ReplaceAll(err.Error(), "\x00", ""), "?")
}

func envelopeOf(row sqlc.Event) events.Envelope {
	return events.Envelope{
		ID: row.ID, OccurredAt: row.OccurredAt, Event: events.Event{
			Type: row.Type, Version: row.Version, Subject: row.Subject, Payload: row.Payload,
			Actor: events.Actor{Kind: events.ActorKind(row.ActorKind), ID: row.ActorID.Bytes},
		},
	}
}
