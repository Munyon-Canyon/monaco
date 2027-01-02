//go:build faultpoints

package governance_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/clock"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func (w *world) relay(publish func(id uuid.UUID)) map[string]func(ctx context.Context) error {
	jobs, err := bus.Bus{
		UoW:  w.uow,
		NATS: testkit.NATS(w.t),
		Log:  slog.New(slog.DiscardHandler),
		Now:  func() time.Time { return w.now },
	}.Jobs(
		w.t.Context(),
		[]bus.Consumer{
			bus.HandlerFirst("test", func(_ context.Context, event events.Envelope) error {
				publish(event.ID)
				return nil
			}, "proposal.created", "vote.cast", "proposal.passed", "proposal.withdrawn", "proposal.voided", "admin.action"),
		},
	)
	w.must(err)
	run := map[string]func(ctx context.Context) error{}
	for _, job := range jobs {
		run[job.Name] = job.Run
	}
	return run
}

func (w *world) receive(run func(ctx context.Context) error, isAll func() bool) {
	w.t.Helper()
	for range 1000 {
		w.must(run(w.t.Context()))
		if isAll() {
			break
		}
		w.must(clock.Wait(w.t.Context(), 10*time.Millisecond))
	}
	w.must(run(w.t.Context()))
}

func TestACrashAfterPublishLosesAndRepeatsNothing(t *testing.T) {
	t.Parallel()
	for flow, c := range map[string]struct {
		run    func(w *world, proposal uuid.UUID)
		events []string
	}{
		"09": {func(*world, uuid.UUID) {}, nil},
		"10": {
			func(w *world, proposal uuid.UUID) { w.ok(w.vote("ben", proposal, "yes")) },
			[]string{"vote.cast", "proposal.passed"},
		},
		"13": {
			func(w *world, proposal uuid.UUID) { w.ok(w.withdraw("ana", proposal)) },
			[]string{"proposal.withdrawn"},
		},
		"13a": {
			func(w *world, proposal uuid.UUID) { w.ok(w.void("admin", proposal, "wrong stock")) },
			[]string{"proposal.voided", "admin.action"},
		},
	} {
		t.Run(flow, func(t *testing.T) {
			t.Parallel()
			if !slices.Contains(listedOutcomes(t, flow), "crash:after-publish") {
				t.Fatalf("flow %s no longer lists the crash", flow)
			}
			w := newWorld(t, "ana", "ben", "admin")
			c.run(w, w.proposed("ana"))
			w.requireEvents(append([]string{"proposal.created"}, c.events...)...)
			sent := map[uuid.UUID]int{}
			run := w.relay(func(id uuid.UUID) { sent[id]++ })
			ctx, _ := faultpoint.Arm(t.Context(), faultpoint.AfterPublish, 1)
			if err := run["bus.relay"](ctx); !errors.As(err, new(faultpoint.CrashError)) {
				t.Fatalf("the relay survived the crash: %v", err)
			}
			w.must(run["bus.relay"](t.Context()))
			var written, unpublished int
			w.must(w.uow.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE published_at IS NULL)
				FROM events`).Scan(&written, &unpublished))
			w.receive(run["bus.test"], func() bool { return len(sent) == written })
			repeated := 0
			for _, times := range sent {
				repeated += times - 1
			}
			if len(sent) != written || repeated != 0 || unpublished != 0 {
				t.Fatalf("%d written, %d arrived, %d again, %d unpublished", written, len(sent), repeated, unpublished)
			}
		})
	}
}

func TestACrashBeforeTheDecidingVoteCommitsLosesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	proposal := w.proposed("ana")
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
	route := "POST /v1/proposals/" + proposal.String() + "/votes"
	if got := w.send(ctx, "ben", route, `{"choice":"yes"}`, w.newKey()); got.HTTPStatus != 500 {
		t.Fatalf("the crash replied %d", got.HTTPStatus)
	}
	w.requireEvents("proposal.created")
	w.ok(w.vote("ben", proposal, "yes"))
	w.requireEvents("proposal.created", "vote.cast", "proposal.passed")
}
