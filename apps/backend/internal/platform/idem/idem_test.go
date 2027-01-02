package idem_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type server struct {
	t       *testing.T
	store   *idem.Store
	handler http.Handler
	now     time.Time
	status  int
	runs    atomic.Int32
	entered chan struct{}
	resume  chan struct{}
}

func newServer(t *testing.T) *server {
	t.Helper()
	uow := db.New(testkit.DB(t))
	var user uuid.UUID
	var now time.Time
	err := uow.QueryRow(t.Context(), "INSERT INTO users (privy_user_id) VALUES ('p') RETURNING id, now()").
		Scan(&user, &now)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, now: now, status: http.StatusCreated}
	s.store = idem.NewStore(uow, func() time.Time { return s.now })
	s.handler = idem.Middleware{
		Store: s.store,
		Log:   slog.New(slog.DiscardHandler),
		User:  func(*http.Request) (uuid.UUID, error) { return user, nil },
		Fail: func(w http.ResponseWriter, _ *http.Request, err error) {
			w.WriteHeader(errs.HTTPStatus(err))
			_, _ = io.WriteString(w, string(errs.CodeOf(err)))
		},
	}.Wrap(http.HandlerFunc(s.serve))
	return s
}

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	run := s.runs.Add(1)
	if s.entered != nil && run == 1 {
		close(s.entered)
		<-s.resume
	}
	body, _ := io.ReadAll(r.Body)
	w.WriteHeader(s.status)
	_, _ = io.WriteString(w, "ran on "+string(body))
}

func (s *server) post(key, path, body string) (int, string) {
	s.t.Helper()
	r := httptest.NewRequestWithContext(s.t.Context(), http.MethodPost, path, strings.NewReader(body))
	r.Header.Set(idem.Header, key)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (s *server) require(what string, gotStatus int, gotBody string, status int, body string, runs int32) {
	s.t.Helper()
	if gotStatus != status || gotBody != body || s.runs.Load() != runs {
		s.t.Fatalf("%s: %d %q after %d runs, want %d %q after %d",
			what, gotStatus, gotBody, s.runs.Load(), status, body, runs)
	}
}

func TestARetriedRequestGetsTheFirstReply(t *testing.T) {
	t.Parallel()
	s, key := newServer(t), uuid.NewString()
	status, body := s.post(key, "/fund", "5")
	s.require("first", status, body, 201, "ran on 5", 1)
	status, body = s.post(strings.ToUpper(key), "/fund", "5")
	s.require("retry", status, body, 201, "ran on 5", 1)
	status, body = s.post(key, "/fund", "6")
	s.require("another body", status, body, 422, "IdempotencyKeyReused", 1)
	status, body = s.post(key, "/withdraw", "5")
	s.require("another route", status, body, 422, "IdempotencyKeyReused", 1)
	status, body = s.post("not-a-uuid", "/fund", "5")
	s.require("no key", status, body, 400, "InvalidInput", 1)
}

func TestAPassingRefusalLeavesTheKeyFree(t *testing.T) {
	t.Parallel()
	s, key := newServer(t), uuid.NewString()
	for i, refusal := range []int{503, 401, 429} {
		s.status = refusal
		status, body := s.post(key, "/fund", "5")
		s.require("refusal", status, body, refusal, "ran on 5", int32(i)+1)
	}
	s.status = http.StatusCreated
	status, body := s.post(key, "/fund", "5")
	s.require("retry", status, body, 201, "ran on 5", 4)
}

func TestALapsedClaimIsTakenOverAndItsSlowOwnerCannotOverwriteTheReply(t *testing.T) {
	t.Parallel()
	s, key := newServer(t), uuid.NewString()
	s.entered, s.resume = make(chan struct{}), make(chan struct{})
	slow := make(chan struct{})
	go func() {
		defer close(slow)
		s.post(key, "/fund", "5")
	}()
	<-s.entered
	status, body := s.post(key, "/fund", "5")
	s.require("while it runs", status, body, 409, "RequestInProgress", 1)

	s.now = s.now.Add(30 * time.Second)
	s.status = http.StatusAccepted
	status, body = s.post(key, "/fund", "5")
	s.require("takeover", status, body, 202, "ran on 5", 2)
	s.status = http.StatusCreated
	close(s.resume)
	<-slow
	status, body = s.post(key, "/fund", "5")
	s.require("after the slow owner ended", status, body, 202, "ran on 5", 2)
}

func TestTheSweepForgetsKeysAfterADay(t *testing.T) {
	t.Parallel()
	s, key := newServer(t), uuid.NewString()
	s.post(key, "/fund", "5")
	for _, c := range []struct {
		age  time.Duration
		want int64
	}{{23 * time.Hour, 0}, {2 * time.Hour, 1}} {
		s.now = s.now.Add(c.age)
		swept, err := s.store.Sweep(t.Context())
		if err != nil || swept != c.want {
			t.Fatalf("swept %d, %v, want %d", swept, err, c.want)
		}
	}
}
