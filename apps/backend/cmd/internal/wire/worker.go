package wire

import (
	"context"
	"time"

	"github.com/nats-io/nats.go"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ranking "github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
)

func (b Backend) Jobs(ctx context.Context, conn *nats.Conn) ([]poller.Job, error) {
	jobs, err := bus.Bus{UoW: b.UoW, NATS: conn, Log: b.Log, Now: b.Now}.Jobs(ctx, b.consumers())
	return append(jobs, b.pollers()...), err
}

func (b Backend) consumers() []bus.Consumer {
	consumers := []bus.Consumer{ //nolint:prealloc // the three without a module list
		bus.InTx("cabal.standing.deleted", plain(b.cabal.Consumers["cabal.standing.deleted"]),
			identity.UserDeleted{}.EventType()),
		bus.InTx("cabal.standing.status", plain(b.cabal.Consumers["cabal.standing.status"]),
			identity.UserAccountStatusChanged{}.EventType()),
		bus.HandlerFirst("ranking.hints", b.jobs.Hints, ranking.SnapshotWritten{}.EventType()),
	}
	for name, c := range b.governance.Consumers {
		consumers = append(consumers, bus.InTx(name, c.Handle, c.Events...))
	}
	for _, c := range b.trading.Consumers {
		consumers = append(consumers, bus.InTx(c.Name, plain(c.Handle), c.EventType))
	}
	for _, c := range b.social.Consumers {
		consumers = append(consumers, bus.InTx(c.Name, c.Handle, c.EventType))
	}
	for _, c := range b.treasury.Consumers {
		consumers = append(consumers, bus.HandlerFirst(c.Name, c.Handle, c.Events...))
	}
	for _, c := range b.funding.Consumers {
		consumers = append(consumers, bus.HandlerFirst(c.Name, c.Handle, c.EventType))
	}
	for _, c := range b.notify.Consumers {
		consumers = append(consumers, bus.HandlerFirst(c.Name, c.Handle, c.EventType))
	}
	for _, c := range b.ops.Consumers {
		consumers = append(consumers, bus.HandlerFirst(c.Name, c.Handle, c.Events...))
	}
	return consumers
}

func plain(
	handle func(ctx context.Context, tx *db.Tx, event events.Event) error,
) func(ctx context.Context, tx *db.Tx, event events.Envelope) error {
	return func(ctx context.Context, tx *db.Tx, event events.Envelope) error { return handle(ctx, tx, event.Event) }
}

func (b Backend) pollers() []poller.Job {
	jobs := []poller.Job{
		{Name: "ranking.valuation", Every: time.Minute, Run: b.jobs.RunValuation},
		{Name: "idem.sweep", Every: time.Hour, Run: func(ctx context.Context) error {
			_, err := b.idem.Sweep(ctx)
			return errs.Wrap(err, "sweep idempotency keys")
		}},
	}
	add := func(name string, every time.Duration, run func(ctx context.Context) error) {
		jobs = append(jobs, poller.Job{Name: name, Every: every, Run: run})
	}
	for name, run := range b.cabal.Pollers {
		add(name, time.Minute, run)
	}
	for name, run := range b.treasury.Pollers {
		add(name, 5*time.Second, run)
	}
	for name, p := range b.market.Pollers {
		add(name, p.Every, p.Run)
	}
	for name, p := range b.trading.Pollers {
		add(name, p.Every, p.Run)
	}
	for name, p := range b.governance.Pollers {
		add(name, p.Every, p.Run)
	}
	for name, p := range b.funding.Pollers {
		add(name, p.Every, p.Run)
	}
	for name, p := range b.ops.Pollers {
		add(name, p.Every, p.Run)
	}
	return jobs
}
