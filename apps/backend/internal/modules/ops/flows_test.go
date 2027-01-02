package ops_test

import (
	"net/http"
	"testing"
)

func TestFlow27DeadLettersEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	for _, verb := range []string{"redrive", "discard"} {
		t.Run(verb, func(t *testing.T) {
			t.Parallel()
			testOutcomes(t, "27", map[string]func(w *world) reply{
				"ok": func(w *world) reply {
					return w.order("admin", verb, w.kill().String(), "fixed")
				},
				"ReasonRequired": func(w *world) reply {
					return w.order("admin", verb, w.kill().String(), " ")
				},
				"DeadLetterNotOpen": func(w *world) reply {
					id := w.kill().String()
					w.order("admin", "discard", id, "too old")
					return w.order("admin", verb, id, "fixed")
				},
				"NotFound": func(w *world) reply {
					return w.order("admin", verb, "treasury.cashout:"+w.newID().String(), "fixed")
				},
				"AdminForbidden": func(w *world) reply {
					return w.order("ana", verb, w.kill().String(), "fixed")
				},
			})
		})
	}
}

func TestFlow39AppConfigEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "39", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			got := w.send(w.t.Context(), "", "GET /v1/app/config", "", "")
			if got.MinIOSBuild == nil || *got.MinIOSBuild != 0 {
				w.t.Errorf("an unset minimum reads as %v, want 0 so no build is blocked", got.MinIOSBuild)
			}
			return got
		},
	})
}

func TestAMalformedOrSignedOutOrderIsRefusedWithoutTouchingTheDelivery(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.kill()
	if got := w.order("admin", "redrive", "treasury.cashout", "fixed"); got.Status != http.StatusBadRequest {
		t.Errorf("an id without an event replied %d", got.Status)
	}
	if got := w.order("nobody", "redrive", id.String(), "fixed"); got.Status != http.StatusUnauthorized {
		t.Errorf("an unknown token replied %d", got.Status)
	}
	w.requireStatus(id, "dead")
}
