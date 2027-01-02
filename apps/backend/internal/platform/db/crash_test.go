//go:build faultpoints

package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestACrashBeforeCommitLeavesNothingAndStopsTheProcess(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	emit := func(tx *db.Tx) error {
		emitPaid(t, tx)
		return nil
	}
	for range 2 {
		if _, isCrash := errors.AsType[faultpoint.CrashError](uow.Do(ctx, emit)); !isCrash {
			t.Fatal("the process went on after it crashed")
		}
	}
	if rows := unpublished(t.Context(), t, uow); len(rows) != 0 {
		t.Fatalf("the crash left %d events", len(rows))
	}
}

func TestACrashAfterPublishRepublishesTheSameEventID(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	if err := uow.Do(t.Context(), func(tx *db.Tx) error {
		emitPaid(t, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stream, sent := map[uuid.UUID]bool{}, 0
	relay := func(ctx context.Context) error {
		return uow.Do(ctx, func(tx *db.Tx) error {
			event := unpublished(ctx, t, tx)[0]
			stream[event.ID] = true
			sent++
			return errors.Join(faultpoint.Hit(ctx, faultpoint.AfterPublish),
				sqlc.New(tx).MarkEventPublished(ctx, event.ID))
		})
	}
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.AfterPublish, 1)
	if err := relay(ctx); err == nil {
		t.Fatal("the relay did not crash")
	}
	if err := relay(t.Context()); err != nil {
		t.Fatal(err)
	}
	if sent != 2 || len(unpublished(t.Context(), t, uow)) != 0 || len(stream) != 1 {
		t.Fatalf("sent %d times under %d ids", sent, len(stream))
	}
}
