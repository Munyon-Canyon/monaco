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
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func (w *world) relay(ctx context.Context, publish func(id uuid.UUID)) error {
	jobs, err := bus.Bus{
		UoW: w.uow,
		Log: slog.New(slog.DiscardHandler),
		Now: func() time.Time { return w.now },
	}.Jobs(
		[]bus.Consumer{
			bus.HandlerFirst("test", func(_ context.Context, event events.Envelope) error {
				publish(event.ID)
				return nil
			}, "proposal.created", "vote.cast", "proposal.passed", "proposal.withdrawn", "proposal.voided", "admin.action"),
		},
	)
	if err != nil {
		return err
	}
	return jobs[0].Run(ctx)
}

func TestACrashAfterPublishResendsTheSameEvents(t *testing.T) {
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
			publish := func(id uuid.UUID) { sent[id]++ }
			ctx, _ := faultpoint.Arm(t.Context(), faultpoint.AfterPublish, 1)
			if err := w.relay(ctx, publish); !errors.As(err, new(faultpoint.CrashError)) {
				t.Fatalf("the relay survived the crash: %v", err)
			}
			w.must(w.relay(t.Context(), publish))
			w.must(w.relay(t.Context(), publish))
			var written, resent int
			w.must(w.uow.QueryRow(t.Context(), `SELECT count(*) FROM events`).Scan(&written))
			for _, times := range sent {
				resent += times - 1
			}
			if len(sent) != written || resent != 1 {
				t.Fatalf("%d events written, %d sent, %d sent again", written, len(sent), resent)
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
