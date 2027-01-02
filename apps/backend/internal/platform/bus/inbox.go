package bus

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
)

const (
	MaxAttempts = 8

	retryGrowth      = 3
	handleWithin     = time.Minute
	recordDeathAgain = 30 * time.Second
)

type inbox struct {
	Bus
	consumer Consumer
	source   jetstream.Consumer
}

func (i inbox) deliverAll(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return errs.Wrap(err, "deliver events")
		}
		batch, err := i.source.FetchNoWait(1)
		if err != nil {
			return errs.Wrap(err, "fetch an event")
		}
		msg, isWaiting := <-batch.Messages()
		if !isWaiting {
			return errs.Wrap(batch.Error(), "fetch an event")
		}
		if err := i.deliver(ctx, msg); err != nil {
			return err
		}
	}
}

func (i inbox) deliver(ctx context.Context, msg jetstream.Msg) error {
	delivery, err := msg.Metadata()
	if err != nil {
		return errs.Wrap(err, "read message metadata")
	}
	var event events.Envelope
	if err := json.Unmarshal(msg.Data(), &event); err != nil {
		return errors.Join(errs.Wrap(err, "decode message"), msg.Term())
	}
	attempt := int32(min(delivery.NumDelivered, math.MaxInt32))
	cause := poller.Safely(func() error {
		ctx, cancel := context.WithTimeout(ctx, handleWithin)
		defer cancel()
		return i.consumer.deliver(ctx, i.UoW, event, attempt)
	})
	switch {
	case cause == nil:
		return errs.Wrap(msg.Ack(), "acknowledge event")
	case faultpoint.Alive(ctx) != nil:
		return cause
	case ctx.Err() != nil:
		return errors.Join(cause, msg.Nak())
	}
	log := i.Log.With(slog.String("consumer", i.consumer.Name), slog.String("event_id", event.ID.String()),
		slog.String("event_type", event.Type), slog.Int("attempt", int(attempt)), slog.Any("error", cause))
	if errs.IsRetryable(cause) && attempt < MaxAttempts {
		log.WarnContext(ctx, "delivery failed, will retry")
		return errs.Wrap(msg.NakWithDelay(i.retryAfter(attempt)), "ask for the event again")
	}
	if _, err := sqlc.New(i.UoW).InsertDeadDelivery(ctx, sqlc.InsertDeadDeliveryParams{
		Consumer: i.consumer.Name, EventID: event.ID, Attempts: attempt, Error: storable(cause),
	}); err != nil {
		return errors.Join(errs.Wrap(err, "record dead delivery"), msg.NakWithDelay(recordDeathAgain))
	}
	log.ErrorContext(ctx, "delivery is dead")
	return errs.Wrap(msg.Ack(), "acknowledge dead event")
}

func (i inbox) retryAfter(attempt int32) time.Duration {
	wait := i.firstRetry
	for range attempt - 1 {
		wait *= retryGrowth
	}
	return wait
}

func storable(err error) string {
	return strings.ToValidUTF8(strings.ReplaceAll(err.Error(), "\x00", ""), "?")
}
