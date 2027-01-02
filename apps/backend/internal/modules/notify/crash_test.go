//go:build faultpoints

package notify_test

import (
	"net/http"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestRegisterAfterACrashStillRegisters(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
	if got := w.send(ctx, "ana", registerRoute, onPhone(phone)); got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	if len(w.owners(phone)) != 0 {
		t.Fatal("the crash left half a registration")
	}
	w.register("ana", onPhone(phone))
	if len(w.owners(phone)) != 1 {
		t.Fatal("the retry did not register the phone")
	}
}

func TestPreferencesAfterACrashKeepTheOldSwitchesUntilTheRetry(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	if got := w.send(ctx, "ana", preferencesRoute, moneyOff); got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	const off = `SELECT cardinality(push_off) FROM users`
	if got := scan[int](w, off); got != 0 {
		t.Fatalf("%d switches off after the crash", got)
	}
	w.requireDone(w.call("ana", preferencesRoute, moneyOff))
	if got := scan[int](w, off); got != 1 {
		t.Fatalf("%d switches off after the retry", got)
	}
}

func TestAPushShowsOnceWhereverTheConsumerCrashes(t *testing.T) {
	t.Parallel()
	for name, crash := range map[string]struct{ nthCommit, accepted int }{
		"before the row is saved":       {1, 0},
		"after apple took it, unmarked": {2, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			ana := w.signUp("ana")
			w.register("ana", onPhone(phone))
			event := w.requestTestPush(ana, "money")
			ctx, fuse := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, crash.nthCommit)
			if err := w.deliver(ctx, event); err == nil || !fuse.IsBlown() {
				t.Fatalf("no crash: %v", err)
			}
			if got := w.apple.Accepted(); got != crash.accepted {
				t.Fatalf("apple had %d pushes at the crash", got)
			}
			w.requireSentEvents(0)
			w.requireDelivered(event)
			shown := w.apple.Shown(phone)
			if len(shown) != 1 || shown[0].CollapseID != scan[string](w, `SELECT id::text FROM notifications`) {
				t.Fatalf("the phone shows %+v, want one push named after its row", shown)
			}
			w.requireStatuses("sent")
			w.requireSentEvents(1)
		})
	}
}
