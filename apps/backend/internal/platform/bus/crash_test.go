//go:build faultpoints

package bus_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestACrashAfterTheHandlerDeliversTheSameEventAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var seen []uuid.UUID
	consumer := bus.HandlerFirst("a", func(_ context.Context, e events.Envelope) error {
		seen = append(seen, e.ID)
		return nil
	}, "test.paid")
	w.start(consumer)
	id := w.emit()
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.AfterPublish, 1)
	if err := w.jobs[0].Run(ctx); err == nil {
		t.Fatal("the worker did not crash")
	}
	w.requireDeliveries("")
	w.start(consumer)
	w.tick()
	w.requireDeliveries("a done 1")
	if len(seen) != 2 || seen[0] != id || seen[1] != id {
		t.Fatalf("delivered %v, want %s twice", seen, id)
	}
}
