package ops_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app/apptest"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	people  map[string]uuid.UUID
	bus     *apptest.Bus
	posthog *apptest.PostHog
	logs    *bytes.Buffer
	module  ops.Module
	handler http.Handler
	ids     atomic.Int64
}

type reply struct {
	Status      int    `json:"-"`
	Code        string `json:"code"`
	MinIOSBuild *int64 `json:"min_ios_build"`
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return newWorldOn(t, testkit.DB(t))
}

func newWorldOn(t *testing.T, pool *pgxpool.Pool) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(pool), people: map[string]uuid.UUID{},
		bus: &apptest.Bus{}, posthog: &apptest.PostHog{}, logs: &bytes.Buffer{},
	}
	for _, handle := range []string{"admin", "ana"} {
		id, err := apptest.People{}.SignUp(t.Context(), w.uow, handle, handle == "admin")
		w.must(err)
		w.people[handle] = id
	}
	w.module = ops.New(ops.Deps{
		UoW: w.uow, Users: apptest.People{}, DeadLetters: w.bus, PostHog: w.posthog,
		Log: slog.New(slog.NewJSONHandler(w.logs, nil)), Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
		Authenticate: func(_ context.Context, token string) (uuid.UUID, error) {
			id, isKnown := w.people[token]
			if !isKnown {
				return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
			}
			return id, nil
		},
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) newID() uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-%012d", w.ids.Add(1)))
}

func (w *world) send(ctx context.Context, token, route, body, key string) reply {
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set(idem.Header, key)
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, r)
	got := reply{Status: recorder.Code}
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
			w.t.Errorf("%s replied %q: %v", route, recorder.Body, err)
		}
	}
	return got
}

func (w *world) order(token, verb, id, reason string) reply {
	return w.orderWithKey(w.t.Context(), token, verb, id, reason, w.newID().String())
}

func (w *world) orderWithKey(ctx context.Context, token, verb, id, reason, key string) reply {
	return w.send(ctx, token, "POST /v1/admin/dead-letters/"+id+"/"+verb, fmt.Sprintf(`{"reason":%q}`, reason), key)
}

func (w *world) kill() domain.DeadLetterID {
	w.t.Helper()
	id, err := w.bus.Kill(w.t.Context(), w.uow, "treasury.cashout", "the pot is short")
	w.must(err)
	return id
}

func (w *world) requireStatus(id domain.DeadLetterID, want string) {
	w.t.Helper()
	var got string
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT coalesce(max(status::text), 'gone') FROM event_deliveries
		WHERE consumer = $1 AND event_id = $2`, id.Consumer, id.EventID).Scan(&got))
	if got != want {
		w.t.Fatalf("the delivery is %s, want %s", got, want)
	}
}

func (w *world) actions() []events.AdminAction {
	w.t.Helper()
	var raw []byte
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT coalesce(jsonb_agg(payload ORDER BY occurred_at), '[]')
		FROM events WHERE type = 'admin.action'`).Scan(&raw))
	var actions []events.AdminAction
	w.must(json.Unmarshal(raw, &actions))
	return actions
}

func (w *world) consumer(name string) ops.Consumer {
	w.t.Helper()
	i := slices.IndexFunc(w.module.Consumers, func(c ops.Consumer) bool { return c.Name == name })
	if i < 0 {
		w.t.Fatalf("no consumer is named %s", name)
	}
	return w.module.Consumers[i]
}

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) reply) {
	t.Helper()
	for outcome := range produce {
		if !slices.Contains(flowCell(t, flow, "outcomes"), outcome) {
			t.Errorf("flow %s does not list %s", flow, outcome)
		}
	}
	for _, outcome := range flowCell(t, flow, "outcomes") {
		t.Run(outcome, func(t *testing.T) {
			t.Parallel()
			run, isCovered := produce[outcome]
			if !isCovered {
				t.Fatalf("no test produces %s", outcome)
			}
			got := run(newWorld(t))
			isRefused := got.Status >= http.StatusBadRequest
			if isRefused != (outcome != "ok") || isRefused && got.Code != outcome {
				t.Fatalf("replied %d %q", got.Status, got.Code)
			}
		})
	}
}

func flowCell(t *testing.T, flow, column string) []string {
	t.Helper()
	flows, err := os.OpenRoot("../../../../../packages/flows/backend")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = flows.Close() }()
	file, err := flows.Open(flow + ".tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	rows := csv.NewReader(file)
	rows.Comma = '\t'
	table, err := rows.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(table[1][slices.Index(table[0], column)], ";")
}
