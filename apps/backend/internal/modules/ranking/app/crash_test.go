//go:build faultpoints

package app_test

import (
	"errors"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestFlow19CrashBeforeCommitLeavesNoPointWithoutItsEvent(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	const readThenSave = 2
	ctx, fuse := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, readThenSave)
	if _, isCrash := errors.AsType[faultpoint.CrashError](w.jobs.RunValuation(ctx)); !isCrash || !fuse.IsBlown() {
		t.Fatal("the run did not crash")
	}
	w.requirePoints(pot)
	w.requireSnapshots(0)
	must(t, w.jobs.RunValuation(t.Context()))
	w.requirePoints(pot, "10000000/10000000/1")
	w.requireSnapshots(1)
}
