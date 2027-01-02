package bus_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type paid struct{ Cents int }

func (paid) EventType() string   { return "test.paid" }
func (paid) EventVersion() int32 { return 1 }

type world struct {
	t    *testing.T
	uow  *db.UnitOfWork
	now  time.Time
	jobs []poller.Job
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{t: t, uow: db.New(testkit.DB(t)), now: time.Unix(1_800_000_000, 0)}
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) start(consumers ...bus.Consumer) {
	w.t.Helper()
	jobs, err := bus.Bus{UoW: w.uow, Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return w.now }}.
		Jobs(consumers)
	w.must(err)
	w.jobs = jobs
}

func (w *world) tick() {
	w.t.Helper()
	for _, job := range w.jobs {
		w.must(job.Run(w.t.Context()))
	}
}

func (w *world) emit() (id uuid.UUID) {
	w.t.Helper()
	event, err := events.New("subject", events.BySystem(), paid{5})
	w.must(err)
	w.must(w.uow.Do(w.t.Context(), func(tx *db.Tx) error {
		id, err = tx.Emit(w.t.Context(), event)
		return err
	}))
	return id
}

func (w *world) deliveries() string {
	w.t.Helper()
	var all string
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT coalesce(string_agg(
		concat_ws(' ', consumer, status, attempts), ', ' ORDER BY consumer), '') FROM event_deliveries`).Scan(&all))
	return all
}

func (w *world) requireDeliveries(want string) {
	w.t.Helper()
	if got := w.deliveries(); got != want {
		w.t.Fatalf("deliveries are %q, want %q", got, want)
	}
}

func (w *world) requirePublished(want bool) {
	w.t.Helper()
	var got bool
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT bool_and(published_at IS NOT NULL) FROM events`).Scan(&got))
	if got != want {
		w.t.Fatalf("the event is published: %t, want %t", got, want)
	}
}

func down() error { return errs.New(errs.Unavailable, "the provider is down") }

func TestAnEventReachesEachConsumerOnceAndIsPublishedAfterTheLast(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var seen []string
	isDown := true
	w.start(
		bus.InTx("a", func(_ context.Context, tx *db.Tx, e events.Envelope) error {
			payload, err := events.Decode[paid](e.Event)
			if tx == nil || payload.Cents != 5 || e.OccurredAt.IsZero() || e.Actor.Kind != events.ActorSystem {
				t.Errorf("a got %+v", e)
			}
			seen = append(seen, "a")
			return err
		}, "test.paid"),
		bus.HandlerFirst("b", func(context.Context, events.Envelope) error {
			if isDown {
				return down()
			}
			seen = append(seen, "b")
			return nil
		}, "test.paid"),
		bus.HandlerFirst("other", func(context.Context, events.Envelope) error { return down() }, "test.other"),
	)
	w.emit()
	w.tick()
	w.requireDeliveries("a done 1")
	w.requirePublished(false)
	isDown = false
	w.tick()
	w.requireDeliveries("a done 1")
	w.now = w.now.Add(time.Second)
	w.tick()
	w.tick()
	w.requireDeliveries("a done 1, b done 2")
	w.requirePublished(true)
	if !slices.Equal(seen, []string{"a", "b"}) {
		t.Fatalf("handled by %v", seen)
	}
}

func TestAFailedHandlerKeepsNothingAndIsNotRecordedAsDone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.start(bus.InTx("a", func(ctx context.Context, tx *db.Tx, _ events.Envelope) error {
		event, err := events.New("half", events.BySystem(), paid{1})
		if err != nil {
			return err
		}
		if _, err := tx.Emit(ctx, event); err != nil {
			return err
		}
		return down()
	}, "test.paid"))
	w.emit()
	w.tick()
	w.requireDeliveries("")
	var count int
	w.must(w.uow.QueryRow(t.Context(), `SELECT count(*) FROM events`).Scan(&count))
	if count != 1 {
		t.Fatalf("the failed handler left %d events", count-1)
	}
}

func TestADeliveryDiesAtOnceWhenRetryingCannotHelpAndAfterEightTriesWhenItMight(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tries := map[string]int{}
	fail := func(name string, cause func() error) bus.Consumer {
		return bus.HandlerFirst(name, func(context.Context, events.Envelope) error {
			tries[name]++
			return cause()
		}, "test.paid")
	}
	w.start(
		fail("bad", func() error { return errs.New(errs.InvalidInput, "bad \x00 payload") }),
		fail("down", down),
		fail("panics", func() error { panic("boom") }),
	)
	w.emit()
	for range 12 {
		w.tick()
		w.now = w.now.Add(time.Hour)
	}
	w.requireDeliveries("bad dead 1, down dead 8, panics dead 8")
	w.requirePublished(true)
	if tries["bad"] != 1 || tries["down"] != bus.MaxAttempts {
		t.Fatalf("tried %v", tries)
	}
}

func TestOneStuckEventDoesNotHoldBackTheNext(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	stuck := w.emit()
	for range 120 {
		w.emit()
	}
	handled := 0
	w.start(bus.InTx("a", func(_ context.Context, _ *db.Tx, e events.Envelope) error {
		if e.ID == stuck {
			return down()
		}
		handled++
		return nil
	}, "test.paid"))
	w.tick()
	if handled != 120 {
		t.Fatalf("handled %d of 120", handled)
	}
}

func TestARedriveReachesOnlyTheConsumerThatDied(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tries := map[string]int{}
	isFixed := false
	w.start(
		bus.HandlerFirst(
			"fine",
			func(context.Context, events.Envelope) error { tries["fine"]++; return nil },
			"test.paid",
		),
		bus.HandlerFirst("dies", func(context.Context, events.Envelope) error {
			tries["dies"]++
			if isFixed {
				return nil
			}
			return errs.New(errs.Conflict, "no")
		}, "test.paid"),
	)
	id := w.emit()
	w.tick()
	letters, err := bus.ListDead(t.Context(), w.uow)
	w.must(err)
	if len(letters) != 1 || letters[0].Consumer != "dies" || letters[0].EventID != id || !letters[0].IsOpen ||
		!strings.Contains(letters[0].Error, "no") {
		t.Fatalf("dead letters are %+v", letters)
	}
	isFixed = true
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		wasOpen, err := bus.Redrive(t.Context(), tx, "dies", id)
		if !wasOpen {
			t.Error("the dead delivery was not open")
		}
		return err
	}))
	w.tick()
	w.requireDeliveries("dies done 1, fine done 1")
	w.requirePublished(true)
	if tries["fine"] != 1 || tries["dies"] != 2 {
		t.Fatalf("tried %v", tries)
	}
}

func TestAStoppedWorkerLeavesItsEventForTheNext(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx, stop := context.WithCancel(t.Context())
	w.start(bus.HandlerFirst("a", func(ctx context.Context, _ events.Envelope) error {
		stop()
		return errs.WrapCode(ctx.Err(), errs.Conflict, errs.Conflict, "cut short")
	}, "test.paid"))
	w.emit()
	if err := w.jobs[0].Run(ctx); err == nil {
		t.Fatal("the cut was not reported")
	}
	w.requireDeliveries("")
}

func TestTwoConsumersMayNotShareAName(t *testing.T) {
	t.Parallel()
	twin := bus.HandlerFirst("a", func(context.Context, events.Envelope) error { return nil }, "test.paid")
	if _, err := (bus.Bus{}).Jobs([]bus.Consumer{twin, twin}); err == nil {
		t.Fatal("one of them would never see an event")
	}
}

func TestARedriveIsNotLostToAPublishThatWaitedForIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	isFixed := false
	w.start(bus.HandlerFirst("dies", func(context.Context, events.Envelope) error {
		if isFixed {
			return nil
		}
		return errs.New(errs.Conflict, "no")
	}, "test.paid"))
	id := w.emit()
	w.must(w.jobs[0].Run(t.Context()))
	isFixed = true
	published := make(chan error, 1)
	waiting, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if _, err := bus.Redrive(waiting, tx, "dies", id); err != nil {
			return err
		}
		go func() { published <- w.jobs[1].Run(waiting) }()
		for isWaiting := false; !isWaiting; {
			if err := w.uow.QueryRow(waiting, `SELECT EXISTS (
				SELECT 1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE a.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted
			)`).Scan(&isWaiting); err != nil {
				return err
			}
		}
		return nil
	}))
	w.must(<-published)
	w.tick()
	w.requireDeliveries("dies done 1")
}
