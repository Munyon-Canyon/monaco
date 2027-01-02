//go:build faultpoints

package identity_test

import (
	"net/http"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestSignInAfterACrashReusesTheWalletPrivyAlreadyMade(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.privy.SignUp("ana", auth.Email)
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	if got := w.send(ctx, ana, "POST /v1/auth/sign-in", nil, ""); got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	w.requireEvents()
	if got := w.call(ana, "POST /v1/auth/sign-in", ""); got.WalletAddress != "address-1" || w.privy.WalletCount() != 1 {
		t.Fatalf("the retry got %+v of %d wallets", got, w.privy.WalletCount())
	}
	w.requireEvents("user.created")
}

func TestDeleteAfterACrashStillDeletesOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	if got := w.send(ctx, ana, "DELETE /v1/me", nil, ""); got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	w.requireOK(w.call(ana, "POST /v1/auth/sign-in", ""))
	if got := w.call(ana, "DELETE /v1/me", ""); got.Status != http.StatusNoContent {
		t.Fatalf("the retry replied %d %s", got.Status, got.Code)
	}
	w.requireEvents("user.created", "user.deleted")
}

func TestABanAfterACrashIsAppliedOnceAndNotRefusedAsARepeat(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin, ana := w.signUpAdmin(), w.newUser("ana")
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
	if got := w.order(ctx, admin, "ban", ana, "spam"); got.Status != http.StatusInternalServerError {
		t.Fatalf("the crash replied %d", got.Status)
	}
	w.requireEvents("user.created", "user.created")
	w.requireDone(w.ban(admin, ana, "spam"))
	w.requireEvents("user.created", "user.created", "user.account_status_changed", "admin.action")
}
