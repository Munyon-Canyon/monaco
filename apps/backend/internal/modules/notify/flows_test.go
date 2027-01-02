package notify_test

import (
	"testing"

	"github.com/google/uuid"
)

func TestFlow24PushNotificationsEndInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	deliverWith := func(breakApple func(w *world)) func(w *world) string {
		return func(w *world) string {
			ana := w.signUp("ana")
			w.register("ana", onPhone(phone))
			event := w.requestTestPush(ana, "money")
			breakApple(w)
			return outcomeOfError(w.deliver(w.t.Context(), event))
		}
	}
	testOutcomes(t, "24", map[string]func(w *world) string{
		"ok": deliverWith(func(*world) {}),
		"InvalidInput": func(w *world) string {
			w.signUp("ana")
			return outcomeOf(w.call("ana", registerRoute, onPhone("not hex")))
		},
		"Unauthorized": func(w *world) string {
			return outcomeOf(w.call("expired", registerRoute, onPhone(phone)))
		},
		"APNSUnavailable": deliverWith(func(w *world) { w.apple.GoDown() }),
		"APNSAuthFailed":  deliverWith(func(w *world) { w.apple.RefuseKey() }),
	})
}

func TestFlow32NotificationPreferencesEndInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "32", map[string]func(w *world) string{
		"ok": func(w *world) string {
			w.signUp("ana")
			return outcomeOf(w.call("ana", preferencesRoute, moneyOff))
		},
		"InvalidInput": func(w *world) string {
			w.signUp("ana")
			return outcomeOf(w.call("ana", preferencesRoute, `{"money":false}`))
		},
		"Unauthorized": func(w *world) string {
			return outcomeOf(w.call("expired", preferencesRoute, allOn))
		},
		"RateLimited": func(w *world) string {
			w.signUp("ana")
			for range 60 {
				w.requireDone(w.call("ana", preferencesRoute, allOn))
			}
			return outcomeOf(w.call("ana", preferencesRoute, allOn))
		},
	})
}

func TestBadDeviceAndPreferenceRequestsChangeNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	w.register("ana", onPhone(phone))
	w.requireDone(w.call("ana", preferencesRoute, moneyOff))
	for _, bad := range []struct{ route, body string }{
		{registerRoute, `{"token":"` + tablet + `","environment":"staging"}`},
		{registerRoute, `{`},
		{"DELETE /v1/devices/short", ""},
		{preferencesRoute, `null`},
		{preferencesRoute, `{"proposal_opened":true,"vote_closing":true,"trade_done":true,"money":null,"replies":true}`},
		{preferencesRoute, allOn[:len(allOn)-1] + `,"marketing":true}`},
	} {
		if got := w.call("ana", bad.route, bad.body); got.Code != "InvalidInput" {
			t.Errorf("%s %s replied %d %s", bad.route, bad.body, got.Status, got.Code)
		}
	}
	if got := w.call("ana", "GET /v1/me/notification-preferences", ""); got.Body !=
		`{"money":false,"proposal_opened":true,"replies":true,"trade_done":true,"vote_closing":true}` {
		t.Errorf("the switches read back as %s", got.Body)
	}
	if len(w.owners(tablet)) != 0 || len(w.owners(phone)) != 1 {
		t.Error("a refused request changed the registered phones")
	}
}

func TestATestPushToNobodyIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	for _, order := range []struct {
		userID uuid.UUID
		kind   string
	}{{uuid.Nil, "money"}, {ana, "marketing"}} {
		if got := outcomeOfError(w.module.SendTestPush(t.Context(), order.userID, order.kind)); got != "InvalidInput" {
			t.Errorf("%+v ended in %s", order, got)
		}
	}
}
