package notify_test

import (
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
	"testing"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns/apnstest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	registerRoute    = "POST /v1/devices"
	preferencesRoute = "PUT /v1/me/notification-preferences"
	allOn            = `{"proposal_opened":true,"vote_closing":true,"trade_done":true,"money":true,"replies":true}`
	moneyOff         = `{"proposal_opened":true,"vote_closing":true,"trade_done":true,"money":false,"replies":true}`

	hex32  = "0123456789abcdef0123456789abcdef"
	phone  = hex32 + hex32
	tablet = hex32 + hex32 + "00"
)

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	apple   *apnstest.Apple
	now     time.Time
	keys    int
	people  map[string]uuid.UUID
	module  notify.Module
	handler http.Handler
}

type reply struct {
	Status int
	Code   string
	Body   string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), apple: apnstest.NewApple(), now: time.Unix(1_800_000_000, 0),
		people: map[string]uuid.UUID{},
	}
	w.module = notify.New(notify.Deps{
		UoW: w.uow, Authenticate: w.authenticate, Users: users{}, Devices: devices{}, APNS: w.apple,
		Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return w.now },
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func (w *world) authenticate(_ context.Context, token string) (uuid.UUID, error) {
	id, isKnown := w.people[token]
	if !isKnown {
		return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
	}
	return id, nil
}

func (w *world) signUp(name string) uuid.UUID {
	w.t.Helper()
	w.people[name] = scan[uuid.UUID](w, `INSERT INTO users (privy_user_id) VALUES ($1) RETURNING id`, name)
	return w.people[name]
}

func (w *world) send(ctx context.Context, token, route, body string) reply {
	w.t.Helper()
	w.keys++
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set(idem.Header, fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys))
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, r)
	var refusal struct {
		Code string `json:"code"`
	}
	if recorder.Code >= http.StatusBadRequest {
		if err := json.Unmarshal(recorder.Body.Bytes(), &refusal); err != nil {
			w.t.Errorf("%s replied %q: %v", route, recorder.Body, err)
		}
	}
	return reply{Status: recorder.Code, Code: refusal.Code, Body: strings.TrimSpace(recorder.Body.String())}
}

func (w *world) call(token, route, body string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), token, route, body)
}

func (w *world) register(token, device string) {
	w.t.Helper()
	w.requireDone(w.call(token, registerRoute, device))
}

func (w *world) requireDone(got reply) {
	w.t.Helper()
	if got.Status != http.StatusNoContent {
		w.t.Fatalf("replied %d %s", got.Status, got.Code)
	}
}

func (w *world) requestTestPush(userID uuid.UUID, kind string) events.Envelope {
	w.t.Helper()
	if err := w.module.SendTestPush(w.t.Context(), userID, kind); err != nil {
		w.t.Fatal(err)
	}
	return w.lastEvent("notify.test_requested")
}

func (w *world) lastEvent(eventType string) events.Envelope {
	w.t.Helper()
	var e events.Envelope
	if err := w.uow.QueryRow(w.t.Context(), `SELECT id, type, version, subject, payload, occurred_at FROM events
		WHERE type = $1 ORDER BY occurred_at DESC LIMIT 1`, eventType).
		Scan(&e.ID, &e.Type, &e.Version, &e.Subject, &e.Payload, &e.OccurredAt); err != nil {
		w.t.Fatal(err)
	}
	return e
}

func (w *world) deliver(ctx context.Context, event events.Envelope) error {
	w.t.Helper()
	for _, consumer := range w.module.Consumers {
		if consumer.EventType == event.Type {
			return consumer.Handle(ctx, event)
		}
	}
	w.t.Fatalf("no consumer for %s", event.Type)
	return nil
}

func (w *world) requireDelivered(event events.Envelope) {
	w.t.Helper()
	if err := w.deliver(w.t.Context(), event); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) requireStatuses(want ...string) {
	w.t.Helper()
	got := scan[[]string](w, `SELECT coalesce(array_agg(status::text ORDER BY created_at), '{}') FROM notifications`)
	if !slices.Equal(got, want) {
		w.t.Fatalf("notifications are %v, want %v", got, want)
	}
}

func (w *world) requireSentEvents(want int) {
	w.t.Helper()
	if got := scan[int](w, `SELECT count(*) FROM events WHERE type = 'notification.sent'`); got != want {
		w.t.Fatalf("%d notification.sent events, want %d", got, want)
	}
}

func (w *world) owners(token string) []uuid.UUID {
	w.t.Helper()
	return scan[[]uuid.UUID](w, `SELECT coalesce(array_agg(user_id), '{}') FROM device_tokens WHERE token = $1`, token)
}

func scan[T any](w *world, sql string, args ...any) T {
	w.t.Helper()
	var value T
	if err := w.uow.QueryRow(w.t.Context(), sql, args...).Scan(&value); err != nil {
		w.t.Fatal(err)
	}
	return value
}

func onPhone(token string) string { return fmt.Sprintf(`{"token":%q,"environment":"sandbox"}`, token) }

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) string) {
	t.Helper()
	listed := listedOutcomes(t, flow)
	for outcome := range produce {
		if !slices.Contains(listed, outcome) {
			t.Errorf("flow %s does not list %s", flow, outcome)
		}
	}
	for _, outcome := range listed {
		if strings.HasPrefix(outcome, "crash:") {
			continue
		}
		t.Run(outcome, func(t *testing.T) {
			t.Parallel()
			run, isCovered := produce[outcome]
			if !isCovered {
				t.Fatalf("no test produces %s", outcome)
			}
			if got := run(newWorld(t)); got != outcome {
				t.Fatalf("ended in %q", got)
			}
		})
	}
}

func outcomeOf(got reply) string {
	if got.Status < http.StatusBadRequest {
		return "ok"
	}
	return got.Code
}

func outcomeOfError(err error) string {
	if err == nil {
		return "ok"
	}
	return string(errs.CodeOf(err))
}

func listedOutcomes(t *testing.T, flow string) []string {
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
	return strings.Split(table[1][slices.Index(table[0], "outcomes")], ";")
}

type users struct{ identity.Users }

func (users) Standing(ctx context.Context, q db.Querier, id uuid.UUID) (identity.Standing, error) {
	var people, deleted int
	err := q.QueryRow(ctx, `SELECT count(*), count(deleted_at) FROM users WHERE id = $1`, id).Scan(&people, &deleted)
	switch {
	case err != nil:
		return "", err
	case people == 0:
		return "", errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
	case deleted == 1:
		return identity.Deleted, nil
	}
	return identity.Active, nil
}

func (users) PushOff(
	ctx context.Context, q db.Querier, ids []uuid.UUID,
) (map[uuid.UUID][]identity.PushKind, error) {
	off := map[uuid.UUID][]identity.PushKind{}
	for _, id := range ids {
		var kinds []identity.PushKind
		if err := q.QueryRow(ctx, `SELECT push_off::text[] FROM users WHERE id = $1`, id).Scan(&kinds); err != nil {
			return nil, err
		}
		off[id] = kinds
	}
	return off, nil
}

func (users) SetPushOff(ctx context.Context, tx *db.Tx, id uuid.UUID, off []identity.PushKind) error {
	kinds := make([]string, 0, len(off))
	for _, kind := range off {
		kinds = append(kinds, string(kind))
	}
	_, err := tx.Exec(ctx, `UPDATE users SET push_off = $2::text[]::push_kind[] WHERE id = $1`, id, kinds)
	return err
}

type devices struct{ identity.Devices }

func (devices) Register(ctx context.Context, tx *db.Tx, d identity.Device) error {
	_, err := tx.Exec(ctx, `INSERT INTO device_tokens (token, user_id, environment) VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE SET user_id = excluded.user_id`, d.Token, d.UserID, string(d.Environment))
	return err
}

func (devices) RemoveOwn(ctx context.Context, tx *db.Tx, userID uuid.UUID, token string) error {
	_, err := tx.Exec(ctx, `DELETE FROM device_tokens WHERE token = $1 AND user_id = $2`, token, userID)
	return err
}

func (devices) TokensOf(ctx context.Context, q db.Querier, ids []uuid.UUID) ([]identity.Device, error) {
	rows, err := q.Query(ctx, `SELECT user_id, token, environment::text FROM device_tokens
		WHERE user_id = ANY($1) ORDER BY token`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []identity.Device
	for rows.Next() {
		var d identity.Device
		if err := rows.Scan(&d.UserID, &d.Token, &d.Environment); err != nil {
			return nil, err
		}
		found = append(found, d)
	}
	return found, rows.Err()
}

func (devices) DeleteFor(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM device_tokens WHERE user_id = $1`, userID)
	return err
}
