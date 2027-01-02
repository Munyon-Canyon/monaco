//go:build faultpoints

package cabal_test

import (
	"net/http"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestEveryCommandAfterACrashBeforeCommitIsAppliedOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		who, route, body string
		want             []string
	}{
		"02 create": {"ana", "POST /v1/cabals", createBody("open"), []string{"cabal.created"}},
		"04 leave":  {"ana", "DELETE /v1/cabals/{id}/members/me", "", []string{"cabal.member_left"}},
		"26 pause": {
			"admin", "POST /v1/admin/cabals/{id}/pause", `{"reason":"odd"}`, []string{"cabal.paused", "admin.action"},
		},
		"29 ban": {
			"admin", "POST /v1/admin/cabals/{id}/ban", `{"reason":"odd"}`, []string{"cabal.banned", "admin.action"},
		},
		"41 join": {"ben", "POST /v1/join-codes/{code}/join", "", []string{"cabal.member_joined"}},
		"42 edit": {"ana", "PATCH /v1/cabals/{id}", `{"name":"Chip bulls"}`, []string{"cabal.updated"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.signUpAdmin()
			w.signUp("ben")
			made := w.create("open")
			w.exec(`DELETE FROM events`)
			route, key, pots := fill(c.route, made), w.newKey(), w.pots.Count()
			ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
			if got := w.send(ctx, c.who, route, c.body, key); got.Status != http.StatusInternalServerError {
				t.Fatalf("the crash replied %d", got.Status)
			}
			w.requireEvents()
			w.exec(`DELETE FROM idempotency_keys`)
			if got := w.send(t.Context(), c.who, route, c.body, key); got.Status >= http.StatusBadRequest {
				t.Fatalf("the retry replied %d %s", got.Status, got.Code)
			}
			w.requireEvents(c.want...)
			if name == "02 create" && w.pots.Count() != pots+1 {
				t.Fatalf("the retry made %d pot wallets", w.pots.Count()-pots)
			}
		})
	}
}
