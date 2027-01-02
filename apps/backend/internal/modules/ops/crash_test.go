//go:build faultpoints

package ops_test

import (
	"net/http"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestARedriveAfterACrashMovesTheDeliveryAndRecordsItOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.kill()
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
	got := w.orderWithKey(ctx, "admin", "redrive", id.String(), "fixed", w.newID().String())
	if got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	w.requireStatus(id, "dead")
	if actions := w.actions(); len(actions) != 0 {
		t.Fatalf("the crash left %+v", actions)
	}
	if got := w.order("admin", "redrive", id.String(), "fixed"); got.Status != http.StatusNoContent {
		t.Fatalf("the retry replied %d %s", got.Status, got.Code)
	}
	w.requireStatus(id, "gone")
	if actions := w.actions(); len(actions) != 1 {
		t.Fatalf("recorded %+v", actions)
	}
}
