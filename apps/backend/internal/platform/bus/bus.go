package bus

import (
	"cmp"
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
)

const (
	Stream = "EVENTS"

	subjectPrefix  = "monaco.events."
	messageKeepFor = 7 * 24 * time.Hour
	dedupeWithin   = 10 * time.Minute
	firstRetry     = time.Second
	ackWait        = handleWithin + 30*time.Second
	relayEvery     = 500 * time.Millisecond
	deliverEvery   = 500 * time.Millisecond
	sweepEvery     = time.Hour
	eventKeepFor   = 30 * 24 * time.Hour
	unlimited      = -1
)

type Bus struct {
	UoW  *db.UnitOfWork
	NATS *nats.Conn
	Log  *slog.Logger
	Now  func() time.Time

	firstRetry time.Duration
	ackWait    time.Duration
}

func Connect(url string) (*nats.Conn, error) {
	if url == "" {
		return nil, errs.New(errs.InvalidInput, "NATS_URL is not set")
	}
	conn, err := nats.Connect(url, nats.MaxReconnects(-1))
	if err != nil {
		return nil, errs.WrapCode(err, errs.Unavailable, errs.Unavailable, "connect to NATS")
	}
	return conn, nil
}

func (b Bus) Jobs(ctx context.Context, consumers []Consumer) ([]poller.Job, error) {
	b.firstRetry, b.ackWait = cmp.Or(b.firstRetry, firstRetry), cmp.Or(b.ackWait, ackWait)
	if err := requireDistinct(consumers); err != nil {
		return nil, err
	}
	js, err := jetstream.New(b.NATS)
	if err != nil {
		return nil, errs.Wrap(err, "open JetStream")
	}
	stream, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name: Stream, Subjects: []string{subjectPrefix + ">"}, MaxAge: messageKeepFor, Duplicates: dedupeWithin,
	})
	if err != nil {
		return nil, errs.Wrap(err, "create the event stream")
	}
	jobs := make([]poller.Job, 0, len(consumers)+2)
	for _, consumer := range consumers {
		job, err := b.subscribe(ctx, stream, consumer)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return append(jobs,
		poller.Job{Name: "bus.relay", Every: relayEvery, Run: relay{b.UoW, js}.publishAll},
		poller.Job{Name: "bus.sweep", Every: sweepEvery, Run: func(ctx context.Context) error {
			_, err := sqlc.New(b.UoW).SweepPublishedEvents(ctx, b.Now().Add(-eventKeepFor))
			return errs.Wrap(err, "sweep published events")
		}},
	), nil
}

func (b Bus) subscribe(
	ctx context.Context, stream jetstream.Stream, consumer Consumer,
) (poller.Job, error) {
	subjects := make([]string, 0, len(consumer.Events))
	for _, eventType := range consumer.Events {
		subjects = append(subjects, subjectOf(eventType))
	}
	source, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable: durableName(consumer), FilterSubjects: subjects, DeliverPolicy: jetstream.DeliverNewPolicy,
		AckPolicy: jetstream.AckExplicitPolicy, AckWait: b.ackWait, MaxDeliver: unlimited,
	})
	inbox := inbox{Bus: b, consumer: consumer, source: source}
	return poller.Job{Name: "bus." + consumer.Name, Every: deliverEvery, Run: inbox.deliverAll},
		errs.Wrap(err, "create consumer "+consumer.Name)
}

func requireDistinct(consumers []Consumer) error {
	known := map[string]bool{}
	for _, consumer := range consumers {
		durable := durableName(consumer)
		if known[durable] || durable == "" || len(consumer.Events) == 0 {
			return errs.New(errs.Internal, "consumer "+consumer.Name+" needs its own name and an event")
		}
		known[durable] = true
	}
	return nil
}

func durableName(consumer Consumer) string { return strings.ReplaceAll(consumer.Name, ".", "-") }
