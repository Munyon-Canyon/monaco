package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type paid struct{ Cents int }

func (paid) EventType() string   { return "test.paid" }
func (paid) EventVersion() int32 { return 1 }

func emitPaid(t *testing.T, tx *db.Tx) uuid.UUID {
	t.Helper()
	event, err := events.New("subject", events.BySystem(), paid{5})
	if err != nil {
		t.Fatal(err)
	}
	id, err := tx.Emit(t.Context(), event)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func unpublished(ctx context.Context, t *testing.T, q db.Querier) []sqlc.Event {
	t.Helper()
	rows, err := sqlc.New(q).ListUndeliveredEvents(ctx, sqlc.ListUndeliveredEventsParams{
		Consumer: "test", Types: []string{paid{}.EventType()}, WaitingIds: []uuid.UUID{}, MaxRows: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAnEventExistsOnlyIfItsTransactionCommitted(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	refused := errors.New("refused")
	if err := uow.Do(t.Context(), func(tx *db.Tx) error {
		emitPaid(t, tx)
		return refused
	}); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	if rows := unpublished(t.Context(), t, uow); len(rows) != 0 {
		t.Fatalf("a rolled back transaction left %d events", len(rows))
	}
	var id uuid.UUID
	if err := uow.Do(t.Context(), func(tx *db.Tx) error {
		id = emitPaid(t, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows := unpublished(t.Context(), t, uow)
	if len(rows) != 1 || rows[0].ID != id || string(rows[0].Payload) != `{"Cents": 5}` {
		t.Fatalf("outbox: %+v", rows)
	}
}

func TestLocksAreTakenCabalFirstAndOnePerClass(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	cabal, user := uuid.New(), uuid.New()
	type step struct {
		class db.LockClass
		id    uuid.UUID
	}
	for name, c := range map[string]struct {
		steps     []step
		isRefused bool
	}{
		"cabal then user":     {[]step{{db.CabalLock, cabal}, {db.UserLock, user}, {db.CabalLock, cabal}}, false},
		"user then cabal":     {[]step{{db.UserLock, user}, {db.CabalLock, cabal}}, true},
		"two cabals":          {[]step{{db.CabalLock, cabal}, {db.CabalLock, uuid.New()}}, true},
		"two people":          {[]step{{db.UserLock, user}, {db.UserLock, uuid.New()}}, true},
		"the same lock twice": {[]step{{db.UserLock, user}, {db.UserLock, user}}, false},
	} {
		err := uow.Do(t.Context(), func(tx *db.Tx) error {
			for _, s := range c.steps {
				if err := tx.Lock(t.Context(), s.class, s.id); err != nil {
					return err
				}
			}
			return nil
		})
		if (err != nil) != c.isRefused {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestALockHoldsOthersOutUntilCommit(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	cabal := uuid.New()
	entered := make(chan struct{})
	err := uow.Do(t.Context(), func(tx *db.Tx) error {
		if err := tx.Lock(t.Context(), db.CabalLock, cabal); err != nil {
			return err
		}
		go func() {
			_ = uow.Do(t.Context(), func(tx *db.Tx) error {
				err := tx.Lock(t.Context(), db.CabalLock, cabal)
				close(entered)
				return err
			})
		}()
		select {
		case <-entered:
			return errors.New("two transactions held one cabal")
		case <-time.After(200 * time.Millisecond):
			return nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	<-entered
}

func TestOneWorkerLeadsUntilItsConnectionCloses(t *testing.T) {
	t.Parallel()
	uow := db.New(testkit.DB(t))
	first, isLeader, err := uow.TryLead(t.Context(), "worker")
	if err != nil || !isLeader {
		t.Fatalf("nobody leads and the first is refused: %v", err)
	}
	if _, isLeader, err := uow.TryLead(t.Context(), "worker"); err != nil || isLeader {
		t.Fatalf("two workers lead: %v", err)
	}
	first.Release(t.Context())
	if first.Check(t.Context()) == nil {
		t.Fatal("a closed connection still claims the lead")
	}
	second, isLeader, err := uow.TryLead(t.Context(), "worker")
	if err != nil || !isLeader {
		t.Fatalf("the lead was not passed on: %v", err)
	}
	second.Release(t.Context())
}
