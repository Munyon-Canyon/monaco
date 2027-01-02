//go:build faultpoints

package db_test

import (
	"errors"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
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
