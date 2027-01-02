package notify_test

import (
	"context"
	"io"
	"testing"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func TestARedeliveredEventShowsOnePush(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	event := w.requestTestPush(ana, "money")
	w.requireDelivered(event)
	w.requireDelivered(event)
	if got := w.apple.Accepted(); got != 1 {
		t.Fatalf("apple got %d pushes", got)
	}
	w.requireStatuses("sent")
	w.requireSentEvents(1)
}

func TestTwoDeliveriesAtOnceShowOnePushAndRecordItOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	event := w.requestTestPush(ana, "money")
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- w.deliver(context.WithoutCancel(t.Context()), event) }()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if got := len(w.apple.Shown(phone)); got != 1 {
		t.Fatalf("the phone shows %d pushes", got)
	}
	w.requireStatuses("sent")
	w.requireSentEvents(1)
}

func TestAPushWaitsForAppleToComeBack(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	event := w.requestTestPush(ana, "money")
	w.apple.GoDown()
	if err := w.deliver(t.Context(), event); err == nil {
		t.Fatal("the delivery was marked done while apple was down")
	}
	w.requireStatuses("pending")
	w.apple.Recover()
	w.requireDelivered(event)
	w.requireStatuses("sent")
	w.requireSentEvents(1)
}

func TestAnUnknownSendErrorIsRetriedAndNotRecordedAsFailed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	event := w.requestTestPush(ana, "money")
	w.apple.Break(phone, io.ErrUnexpectedEOF)
	if err := w.deliver(t.Context(), event); err == nil {
		t.Fatal("the delivery was marked done")
	}
	w.requireStatuses("pending")
}

func TestASwitchStopsOnlyItsOwnKind(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	w.requireDone(w.call("ana", preferencesRoute, moneyOff))
	w.requireDelivered(w.requestTestPush(ana, "money"))
	w.requireStatuses()
	w.requireDelivered(w.requestTestPush(ana, "replies"))
	w.requireStatuses("sent")
}

func TestAnUninstalledPhoneIsForgottenAndTheOtherStillRings(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.register("ana", onPhone(phone))
	w.register("ana", onPhone(tablet))
	w.apple.Uninstall(phone)
	w.requireDelivered(w.requestTestPush(ana, "money"))
	if len(w.owners(phone)) != 0 || len(w.owners(tablet)) != 1 || len(w.apple.Shown(tablet)) != 1 {
		t.Fatalf("phone kept %v, tablet kept %v", w.owners(phone), w.owners(tablet))
	}
	w.requireStatuses("sent")
}

func TestAPushNoPhoneTookIsFailedWithItsReason(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.requireDelivered(w.requestTestPush(ana, "money"))
	w.register("ana", onPhone(phone))
	w.apple.Reject(phone)
	w.requireDelivered(w.requestTestPush(ana, "money"))
	w.requireStatuses("failed", "failed")
	w.requireSentEvents(0)
	if len(w.owners(phone)) != 1 {
		t.Error("a rejected push forgot the phone")
	}
	if got := scan[int](w, `SELECT count(DISTINCT error) FROM notifications`); got != 2 {
		t.Errorf("%d reasons recorded, want 2", got)
	}
}

func TestSigningOutCannotSilenceTheNextOwnerOfThePhone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	ben := w.signUp("ben")
	w.register("ana", onPhone(phone))
	w.register("ben", onPhone(phone))
	w.requireDone(w.call("ana", "DELETE /v1/devices/"+phone, ""))
	if got := w.owners(phone); len(got) != 1 || got[0] != ben {
		t.Fatalf("the phone belongs to %v", got)
	}
	for range 2 {
		w.requireDone(w.call("ben", "DELETE /v1/devices/"+phone, ""))
	}
	if got := w.owners(phone); len(got) != 0 {
		t.Fatalf("the phone still belongs to %v", got)
	}
}

func TestADeletedAccountKeepsNoPhone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	w.signUp("ben")
	w.register("ana", onPhone(phone))
	w.register("ben", onPhone(tablet))
	event, err := events.New(ana.String(), events.ByUser(ana), identity.UserDeleted{UserID: ana})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.uow.Do(t.Context(), func(tx *db.Tx) error {
		_, err := tx.Emit(t.Context(), event)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w.requireDelivered(w.lastEvent("user.deleted"))
	}
	if len(w.owners(phone)) != 0 || len(w.owners(tablet)) != 1 {
		t.Fatalf("ana's phone %v, ben's tablet %v", w.owners(phone), w.owners(tablet))
	}
}
