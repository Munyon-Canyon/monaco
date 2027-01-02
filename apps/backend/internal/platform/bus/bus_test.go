package bus_test

import (
	"context"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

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

type applied struct{ Cents int }

func (applied) EventType() string   { return "test.applied" }
func (applied) EventVersion() int32 { return 1 }

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	nats    *nats.Conn
	ackWait time.Duration
	jobs    []poller.Job
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{t: t, uow: db.New(testkit.DB(t)), nats: testkit.NATS(t), ackWait: time.Minute}
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) start(consumers ...bus.Consumer) {
	w.t.Helper()
	jobs, err := bus.Bus{UoW: w.uow, NATS: w.nats, Log: slog.New(slog.DiscardHandler), Now: time.Now}.
		Hurried(time.Millisecond, w.ackWait).Jobs(w.t.Context(), consumers)
	w.must(err)
	w.jobs = jobs
}

func (w *world) job(name string) poller.Job {
	w.t.Helper()
	at := slices.IndexFunc(w.jobs, func(job poller.Job) bool { return job.Name == "bus."+name })
	if at < 0 {
		w.t.Fatalf("no job %s", name)
	}
	return w.jobs[at]
}

func (w *world) relay() {
	w.t.Helper()
	w.must(w.job("relay").Run(w.t.Context()))
}

func (w *world) tick() {
	w.t.Helper()
	w.relay()
	for _, job := range w.jobs {
		w.must(job.Run(w.t.Context()))
	}
}

func (w *world) until(what string, isTrue func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		w.tick()
		if isTrue() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	w.t.Fatalf("never: %s; deliveries are %q", what, w.deliveries())
}

func (w *world) untilDeliveries(want string) {
	w.t.Helper()
	w.until("deliveries are "+want, func() bool { return w.deliveries() == want })
}

func (w *world) emit() (id uuid.UUID) {
	w.t.Helper()
	w.must(w.uow.Do(w.t.Context(), func(tx *db.Tx) (err error) {
		id, err = emit(w.t.Context(), tx, paid{5})
		return err
	}))
	return id
}

func emit(ctx context.Context, tx *db.Tx, payload events.Payload) (uuid.UUID, error) {
	event, err := events.New("subject", events.BySystem(), payload)
	if err != nil {
		return uuid.Nil, err
	}
	return tx.Emit(ctx, event)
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

func (w *world) count(eventType string) (count int) {
	w.t.Helper()
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT count(*) FROM events WHERE type = $1`, eventType).Scan(&count))
	return count
}

func (w *world) redrive(consumer string, id uuid.UUID) {
	w.t.Helper()
	w.must(w.uow.Do(w.t.Context(), func(tx *db.Tx) error {
		wasOpen, err := bus.Redrive(w.t.Context(), tx, consumer, id)
		if !wasOpen {
			w.t.Error("the dead delivery was not open")
		}
		return err
	}))
}

func down() error { return errs.New(errs.Unavailable, "the provider is down") }

func TestAnEventReachesEachConsumerOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var seen []string
	isDown := true
	w.start(
		bus.InTx("a.in_tx", func(_ context.Context, tx *db.Tx, e events.Envelope) error {
			payload, err := events.Decode[paid](e.Event)
			if tx == nil || payload.Cents != 5 || e.OccurredAt.IsZero() || e.Actor.Kind != events.ActorSystem {
				t.Errorf("a got %+v", e)
			}
			seen = append(seen, "a")
			return err
		}, "test.paid"),
		bus.HandlerFirst("b.first", func(context.Context, events.Envelope) error {
			if isDown {
				isDown = false
				return down()
			}
			seen = append(seen, "b")
			return nil
		}, "test.paid"),
		bus.HandlerFirst("other", func(context.Context, events.Envelope) error { return down() }, "test.other"),
	)
	w.emit()
	w.untilDeliveries("a.in_tx done 1, b.first done 2")
	w.tick()
	w.requirePublished(true)
	if !slices.Equal(seen, []string{"a", "b"}) {
		t.Fatalf("handled by %v", seen)
	}
}

func TestAnEventWaitsInTheOutboxUntilAWorkerRuns(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.emit()
	w.requirePublished(false)
	w.start(bus.InTx("a", func(context.Context, *db.Tx, events.Envelope) error { return nil }, "test.paid"))
	w.untilDeliveries("a done 1")
	w.requirePublished(true)
}

func (w *world) apply(ctx context.Context, tx *db.Tx) error {
	_, err := emit(ctx, tx, applied{})
	return err
}

func (w *world) requireCrash(job string) {
	w.t.Helper()
	hasReturned := false
	w.untilDead(func() {
		_ = w.job(job).Run(w.t.Context())
		hasReturned = true
	})
	if hasReturned {
		w.t.Fatal("the worker did not crash")
	}
	w.requireDeliveries("")
	if w.count("test.applied") != 0 {
		w.t.Fatal("the crashed handler left its effect behind")
	}
}

func TestAConsumerThatCrashesMidHandlerGetsTheEventAgainAndAppliesItOnce(t *testing.T) {
	t.Parallel()
	for mode, consumer := range map[string]func(w *world, crash func()) bus.Consumer{
		"in one transaction": func(w *world, crash func()) bus.Consumer {
			return bus.InTx("a", func(ctx context.Context, tx *db.Tx, _ events.Envelope) error {
				err := w.apply(ctx, tx)
				crash()
				return err
			}, "test.paid")
		},
		"handler first": func(w *world, crash func()) bus.Consumer {
			return bus.HandlerFirst("a", func(ctx context.Context, _ events.Envelope) error {
				crash()
				return w.uow.Do(ctx, func(tx *db.Tx) error { return w.apply(ctx, tx) })
			}, "test.paid")
		},
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.ackWait = 500 * time.Millisecond
			runs := 0
			w.start(consumer(w, func() {
				runs++
				if runs == 1 {
					runtime.Goexit()
				}
			}))
			w.emit()
			w.relay()
			w.requireCrash("a")
			w.untilDeliveries("a done 2")
			time.Sleep(2 * w.ackWait)
			w.tick()
			if got := w.count("test.applied"); got != 1 || runs != 2 {
				t.Fatalf("applied %d times in %d runs", got, runs)
			}
		})
	}
}

func (w *world) untilDead(run func()) {
	w.t.Helper()
	dead := make(chan struct{})
	go func() {
		defer close(dead)
		run()
	}()
	select {
	case <-dead:
	case <-time.After(30 * time.Second):
		w.t.Fatal("the worker never stopped")
	}
}

func TestAnEventThatComesTwiceIsHandledOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tries := map[string]int{}
	w.start(
		bus.InTx("a", func(context.Context, *db.Tx, events.Envelope) error { tries["a"]++; return nil }, "test.paid"),
		bus.HandlerFirst("b", func(context.Context, events.Envelope) error { tries["b"]++; return nil }, "test.paid"),
		bus.HandlerFirst(
			"late",
			func(context.Context, events.Envelope) error { tries["late"]++; return nil },
			"test.applied",
		),
	)
	w.emit()
	w.untilDeliveries("a done 1, b done 1")
	_, err := w.uow.Exec(t.Context(), `UPDATE events SET published_at = NULL`)
	w.must(err)
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		_, err := emit(t.Context(), tx, applied{})
		return err
	}))
	w.untilDeliveries("a done 1, b done 1, late done 1")
	w.tick()
	if tries["a"] != 1 || tries["b"] != 1 {
		t.Fatalf("handled %v", tries)
	}
}

func TestAFailedHandlerKeepsNothingAndIsNotRecordedAsDone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tries := 0
	w.start(bus.InTx("a", func(ctx context.Context, tx *db.Tx, _ events.Envelope) error {
		tries++
		if _, err := emit(ctx, tx, applied{1}); err != nil {
			return err
		}
		return down()
	}, "test.paid"))
	w.emit()
	w.until("the handler ran", func() bool { return tries > 0 })
	w.requireDeliveries("")
	if got := w.count("test.applied"); got != 0 {
		t.Fatalf("the failed handler left %d events", got)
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
	w.untilDeliveries("bad dead 1, down dead 8, panics dead 8")
	w.tick()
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
	w.until("the other 120 are handled", func() bool { return handled == 120 })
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
	w.untilDeliveries("dies dead 1, fine done 1")
	letters, err := bus.ListDead(t.Context(), w.uow)
	w.must(err)
	if len(letters) != 1 || letters[0].Consumer != "dies" || letters[0].EventID != id || !letters[0].IsOpen ||
		!strings.Contains(letters[0].Error, "no") {
		t.Fatalf("dead letters are %+v", letters)
	}
	isFixed = true
	w.redrive("dies", id)
	w.untilDeliveries("dies done 1, fine done 1")
	w.tick()
	w.requirePublished(true)
	if tries["fine"] != 1 || tries["dies"] != 2 {
		t.Fatalf("tried %v", tries)
	}
}

func TestAStoppedWorkerLeavesItsEventForTheNext(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	isStopped := false
	w.start(bus.HandlerFirst("a", func(ctx context.Context, _ events.Envelope) error {
		if isStopped {
			return nil
		}
		isStopped = true
		stop()
		return errs.WrapCode(ctx.Err(), errs.Conflict, errs.Conflict, "cut short")
	}, "test.paid"))
	w.emit()
	w.relay()
	for !isStopped {
		if err := w.job("a").Run(ctx); err == nil && isStopped {
			t.Fatal("the cut was not reported")
		}
	}
	w.requireDeliveries("")
	w.untilDeliveries("a done 2")
}

func TestTwoConsumersMayNotShareAName(t *testing.T) {
	t.Parallel()
	twin := bus.HandlerFirst("a", func(context.Context, events.Envelope) error { return nil }, "test.paid")
	if _, err := (bus.Bus{}).Jobs(t.Context(), []bus.Consumer{twin, twin}); err == nil {
		t.Fatal("one of them would never see an event")
	}
}

func TestARedriveIsNotLostToARelayThatWaitedForIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.start(bus.HandlerFirst("dies", func(context.Context, events.Envelope) error {
		return errs.New(errs.Conflict, "no")
	}, "test.paid"))
	id := w.emit()
	w.untilDeliveries("dies dead 1")
	_, err := w.uow.Exec(t.Context(), `UPDATE events SET published_at = NULL`)
	w.must(err)
	relayed := make(chan error, 1)
	waiting, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	relay := w.job("relay")
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if _, err := bus.Redrive(waiting, tx, "dies", id); err != nil {
			return err
		}
		go func() { relayed <- relay.Run(waiting) }()
		for isWaiting := false; !isWaiting; {
			if err := w.uow.QueryRow(waiting, `SELECT EXISTS (
				SELECT 1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE a.datname = current_database() AND NOT l.granted
			)`).Scan(&isWaiting); err != nil {
				return err
			}
		}
		return nil
	}))
	w.must(<-relayed)
	w.requirePublished(false)
}
