//go:build faultpoints

package bus_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func (w *world) requireMessages(want uint64) {
	w.t.Helper()
	js, err := jetstream.New(w.nats)
	w.must(err)
	stream, err := js.Stream(w.t.Context(), bus.Stream)
	w.must(err)
	if got := stream.CachedInfo().State.Msgs; got != want {
		w.t.Fatalf("JetStream holds %d messages, want %d", got, want)
	}
}

func TestARelayThatCrashesAfterPublishingSendsTheEventOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var seen []uuid.UUID
	w.start(bus.HandlerFirst("a", func(_ context.Context, e events.Envelope) error {
		seen = append(seen, e.ID)
		return nil
	}, "test.paid"))
	id := w.emit()
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.AfterPublish, 1)
	if err := w.job("relay").Run(ctx); err == nil {
		t.Fatal("the relay did not crash")
	}
	w.requirePublished(false)
	w.untilDeliveries("a done 1")
	w.requirePublished(true)
	w.requireMessages(1)
	if len(seen) != 1 || seen[0] != id {
		t.Fatalf("delivered %v, want %s once", seen, id)
	}
}
