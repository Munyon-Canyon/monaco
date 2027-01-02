package identity_test

import (
	"math/big"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
)

func TestFlow01SignInEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	const route = "POST /v1/auth/sign-in"
	testOutcomes(t, "01", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.call(w.privy.SignUp("ana", auth.Apple), route, "")
		},
		"Unauthorized": func(w *world) reply {
			return w.call("expired", route, "")
		},
		"LoginMethodNotAllowed": func(w *world) reply {
			return w.call(w.privy.SignUp("ana", auth.Phone), route, "")
		},
		"AccountDeleted": func(w *world) reply {
			ana := w.signUp("ana")
			w.call(ana, "DELETE /v1/me", "")
			return w.call(ana, route, "")
		},
		"PrivyUnavailable": func(w *world) reply {
			ana := w.privy.SignUp("ana", auth.Email)
			w.privy.GoDown()
			return w.call(ana, route, "")
		},
	})
}

func TestFlow01aSetHandleEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	const route = "PUT /v1/me/handle"
	testOutcomes(t, "01a", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.call(w.signUp("ana"), route, `{"handle":"Ana_1"}`)
		},
		"HandleInvalid": func(w *world) reply {
			return w.call(w.signUp("ana"), route, `{"handle":"ana maria"}`)
		},
		"HandleReserved": func(w *world) reply {
			return w.call(w.signUp("ana"), route, `{"handle":"Monaco"}`)
		},
		"HandleTaken": func(w *world) reply {
			w.requireOK(w.call(w.signUp("ben"), route, `{"handle":"ana"}`))
			return w.call(w.signUp("ana"), route, `{"handle":"ANA"}`)
		},
	})
}

func TestFlow01eDeleteAccountEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	deleteWith := func(holding treasury.Holding) func(w *world) reply {
		return func(w *world) reply {
			ana := w.signUp("ana")
			w.balances.holding = holding
			return w.call(ana, "DELETE /v1/me", "")
		}
	}
	shares := map[uuid.UUID]*big.Int{uuid.Max: big.NewInt(1)}
	testOutcomes(t, "01e", map[string]func(w *world) reply{
		"ok":                  deleteWith(treasury.Holding{}),
		"AccountHasPositions": deleteWith(treasury.Holding{Cash: big.NewInt(1), Shares: shares}),
		"AccountHasBalance":   deleteWith(treasury.Holding{Cash: big.NewInt(1)}),
	})
}

func TestFlow23ProfileEditEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	const route = "PATCH /v1/me"
	testOutcomes(t, "23", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.call(w.signUp("ana"), route, `{"display_name":"Ana María"}`)
		},
		"DisplayNameInvalid": func(w *world) reply {
			return w.call(w.signUp("ana"), route, `{"display_name":"  "}`)
		},
	})
}

func TestFlow23aProfilePhotoEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "23a", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.uploadNew(w.signUp("ana"))
		},
		"PhotoInvalid": func(w *world) reply {
			return w.upload(w.signUp("ana"), []byte("<svg onload=alert(1)>"), w.newKey())
		},
		"StorageUnavailable": func(w *world) reply {
			ana := w.signUp("ana")
			w.photos.isDown = true
			return w.uploadNew(ana)
		},
		"RateLimited": func(w *world) reply {
			ana := w.signUp("ana")
			for range 10 {
				w.requireOK(w.uploadNew(ana))
			}
			return w.uploadNew(ana)
		},
	})
}

func TestFlow47BanUserEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "47", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.ban(w.signUpAdmin(), w.newUser("ana"), "spam")
		},
		"ReasonRequired": func(w *world) reply {
			return w.ban(w.signUpAdmin(), w.newUser("ana"), "  ")
		},
		"AdminForbidden": func(w *world) reply {
			return w.ban(w.signUp("ben"), w.newUser("ana"), "spam")
		},
		"UserNotFound": func(w *world) reply {
			return w.ban(w.signUpAdmin(), uuid.Nil, "spam")
		},
		"AlreadyBanned": func(w *world) reply {
			admin, ana := w.signUpAdmin(), w.newUser("ana")
			w.requireDone(w.ban(admin, ana, "spam"))
			return w.ban(admin, ana, "spam")
		},
		"NotBanned": func(w *world) reply {
			return w.unban(w.signUpAdmin(), w.newUser("ana"), "appeal")
		},
	})
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.requireOK(w.call(ana, "PUT /v1/me/handle", `{"handle":"Ana"}`))
	w.requireOK(w.call(ana, "PATCH /v1/me", `{"display_name":" Ana M "}`))
	w.requireOK(w.uploadNew(ana))

	me := w.call(ana, "POST /v1/auth/sign-in", "")
	w.requireOK(me)
	if me.Handle == nil || *me.Handle != "ana" || me.DisplayName != "Ana M" || me.WalletAddress != "address-1" ||
		me.PhotoURL == nil || !strings.HasPrefix(*me.PhotoURL, "https://photos.test/profile-photos/"+me.ID.String()) {
		t.Fatalf("the saved profile reads back as %+v", me)
	}
	if got := w.call(ana, "DELETE /v1/me", ""); got.Status != http.StatusNoContent {
		t.Fatalf("delete replied %d %s", got.Status, got.Code)
	}
}
