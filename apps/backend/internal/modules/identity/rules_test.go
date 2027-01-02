package identity_test

import (
	"bufio"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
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
	w.balances.holding = app.Holding{IsMoneyMoving: true, HasCash: true}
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
	for route := range identity.Routes(identity.Deps{}) {
		if !slices.Contains(specified, route) {
			t.Errorf("openapi.yaml misses %s", route)
		}
	}
}
