package identity_test

import (
	"bufio"
	"math/big"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func TestParallelFirstSignInsDoNotCreateTwoUsersOrFail(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.privy.SignUp("ana", auth.Email)
	replies := make([]reply, 8)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() { replies[i] = w.call(ana, "POST /v1/auth/sign-in", "") })
	}
	wg.Wait()
	for _, got := range replies {
		w.requireOK(got)
		if got.ID != replies[0].ID || got.WalletAddress != "address-1" {
			t.Fatalf("one person signed in as %+v and %+v", replies[0], got)
		}
	}
	w.requireEvents("user.created")
}

func TestASignInThatRacesADeleteIsToldTheAccountIsDeleted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	signedIn := make(chan reply, 1)
	w.balances.onRead = func(tx *db.Tx) {
		if _, err := tx.Exec(t.Context(), `LOCK TABLE wallets IN ACCESS EXCLUSIVE MODE`); err != nil {
			t.Error(err)
		}
		go func() { signedIn <- w.call(ana, "POST /v1/auth/sign-in", "") }()
		w.waitForBlockedWalletRead()
	}
	w.requireDone(w.call(ana, "DELETE /v1/me", ""))
	if got := <-signedIn; got.Status != http.StatusForbidden || got.Code != "AccountDeleted" {
		t.Fatalf("replied %d %q", got.Status, got.Code)
	}
}

func (w *world) waitForBlockedWalletRead() {
	w.t.Helper()
	for range 1000 {
		var isBlocked bool
		if err := w.uow.QueryRow(w.t.Context(), `SELECT EXISTS (
			SELECT FROM pg_locks JOIN pg_database d ON d.oid = database
			WHERE datname = current_database() AND relation = 'wallets'::regclass AND NOT granted
		) FROM pg_sleep(0.005)`).Scan(&isBlocked); err != nil {
			w.t.Error(err)
			return
		}
		if isBlocked {
			return
		}
	}
	w.t.Error("the sign-in never reached the wallet read")
}

func TestABanAndItsLiftAreAuditedOnceEachWithAReason(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin, ana := w.signUpAdmin(), w.newUser("ana")
	route, key := "POST /v1/admin/users/"+ana.String()+"/ban", w.newKey()
	for range 2 {
		w.requireDone(w.send(t.Context(), admin, route, []byte(`{"reason":" spam "}`), key))
	}
	w.requireDone(w.unban(admin, ana, "appeal"))
	w.requireEvents("user.created", "user.created",
		"user.account_status_changed", "admin.action", "user.account_status_changed", "admin.action")
	var log []string
	if err := w.uow.QueryRow(t.Context(), `SELECT array_agg(concat_ws(' ', payload ->> 'standing',
			payload ->> 'action', payload ->> 'target_type', payload ->> 'reason') ORDER BY occurred_at)
		FROM events WHERE actor_kind = 'admin' AND subject = $1::text
			AND $1 IN (payload ->> 'user_id', payload ->> 'target_id')`, ana.String()).Scan(&log); err != nil {
		t.Fatal(err)
	}
	if want := []string{"banned", "user_ban user spam", "active", "user_unban user appeal"}; !slices.Equal(log, want) {
		t.Fatalf("the audit reads %q, want %q", log, want)
	}
}

func TestALaterSignInNeedsNoWalletFromPrivy(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	w.signUp("ana")
	w.requireEvents("user.created")
	if w.privy.WalletRequests() != 1 {
		t.Fatalf("privy was asked for a wallet %d times", w.privy.WalletRequests())
	}
}

func TestDeleteIsRefusedWhileMoneyMovesSoARefundCannotLandOnATombstone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.balances.holding = treasury.Holding{IsMoneyMoving: true, Cash: big.NewInt(1)}
	if got := w.call(ana, "DELETE /v1/me", ""); got.Code != "AccountHasPositions" {
		t.Fatalf("replied %d %q", got.Status, got.Code)
	}
	w.requireEvents("user.created")
	w.requireOK(w.call(ana, "POST /v1/auth/sign-in", ""))
}

func TestARetriedDeleteSucceedsOnceAndFreesTheHandle(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.signUp("ana"), w.signUp("ben")
	w.requireOK(w.call(ana, "PUT /v1/me/handle", `{"handle":"ana"}`))
	for range 2 {
		if got := w.call(ana, "DELETE /v1/me", ""); got.Status != http.StatusNoContent {
			t.Fatalf("replied %d %s", got.Status, got.Code)
		}
	}
	w.requireEvents("user.created", "user.created", "user.profile_updated", "user.deleted")
	if got := w.call(ana, "PATCH /v1/me", `{"display_name":"Ghost"}`); got.Code != "AccountDeleted" {
		t.Fatalf("a deleted person edited their profile: %d %q", got.Status, got.Code)
	}
	w.requireOK(w.call(ben, "PUT /v1/me/handle", `{"handle":"ana"}`))
}

func TestAValidTokenOfAStrangerIsNotSignedIn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	stranger := w.privy.SignUp("stranger", auth.Email)
	for _, route := range []string{"DELETE /v1/me", "PATCH /v1/me", "PUT /v1/me/handle", "POST /v1/me/profile-photo"} {
		if got := w.call(stranger, route, `{}`); got.Status != http.StatusUnauthorized {
			t.Errorf("%s replied %d", route, got.Status)
		}
	}
}

func TestARetriedPhotoUploadIsStoredOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, key := w.signUp("ana"), w.newKey()
	first, retry := w.upload(ana, tinyPNG(t), key), w.upload(ana, tinyPNG(t), key)
	w.requireOK(retry)
	if w.photos.puts != 1 || *first.PhotoURL != *retry.PhotoURL {
		t.Fatalf("stored %d times, as %s and %s", w.photos.puts, *first.PhotoURL, *retry.PhotoURL)
	}
	w.requireEvents("user.created", "user.profile_updated")
}

func TestAPhotoOverTheByteLimitIsCalledPhotoInvalid(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	photo := append(tinyPNG(t), make([]byte, domain.MaxPhotoBytes)...)
	if got := w.upload(w.signUp("ana"), photo, w.newKey()); got.Code != "PhotoInvalid" {
		t.Fatalf("replied %d %q", got.Status, got.Code)
	}
}

func TestTheUploadLimitIsPerPersonAndEndsAfterAnHour(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.signUp("ana"), w.signUp("ben")
	for range 11 {
		w.uploadNew(ana)
	}
	w.requireOK(w.uploadNew(ben))
	w.now = w.now.Add(time.Hour)
	w.requireOK(w.uploadNew(ana))
}

func TestEveryServedRouteIsInTheSpec(t *testing.T) {
	t.Parallel()
	file, err := os.Open("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	var specified []string
	path := ""
	for lines := bufio.NewScanner(file); lines.Scan(); {
		line := lines.Text()
		indent := len(line) - len(strings.TrimLeft(line, " "))
		name := strings.TrimSuffix(strings.TrimSpace(line), ":")
		switch {
		case indent == 2:
			path = name
		case indent == 4 && strings.HasPrefix(path, "/"):
			specified = append(specified, strings.ToUpper(name)+" "+path)
		}
	}
	for route := range identity.New(identity.Deps{}).Routes {
		if !slices.Contains(specified, route) {
			t.Errorf("openapi.yaml misses %s", route)
		}
	}
}
