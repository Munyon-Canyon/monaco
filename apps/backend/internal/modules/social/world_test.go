package social_test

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
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/social"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type world struct {
	t         *testing.T
	uow       *db.UnitOfWork
	proposals *proposals
	ably      *ably
	gauge     *gauge
	now       time.Time
	keys      int
	module    social.Module
	handler   http.Handler
}

type reply struct {
	Status      int       `json:"-"`
	Code        string    `json:"code"`
	ID          uuid.UUID `json:"id"`
	Posts       []post    `json:"posts"`
	Comments    []comment `json:"comments"`
	Reports     []report  `json:"reports"`
	Channels    []string  `json:"channels"`
	UnreadCount int       `json:"unread_count"`
	NextCursor  string    `json:"next_cursor"`
}

type post struct {
	ID         uuid.UUID      `json:"id"`
	Kind       string         `json:"kind"`
	Actor      *named         `json:"actor"`
	Cabal      *named         `json:"cabal"`
	Proposal   map[string]any `json:"proposal"`
	Trade      map[string]any `json:"trade"`
	PriceMove  map[string]any `json:"price_move"`
	ReplyCount int            `json:"reply_count"`
	Reactions  []reaction     `json:"reactions"`
}

type named struct {
	ID uuid.UUID `json:"id"`
}

type reaction struct {
	Emoji  string `json:"emoji"`
	Count  int    `json:"count"`
	IsMine bool   `json:"is_mine"`
}

type comment struct {
	ID            uuid.UUID  `json:"id"`
	ParentID      *uuid.UUID `json:"parent_id"`
	ReplyToUserID *uuid.UUID `json:"reply_to_user_id"`
	Author        *named     `json:"author"`
	SystemOutcome string     `json:"system_outcome"`
	Body          *string    `json:"body"`
	IsDeleted     bool       `json:"is_deleted"`
	Reactions     []reaction `json:"reactions"`
}

type report struct {
	ID          uuid.UUID `json:"id"`
	TargetType  string    `json:"target_type"`
	TargetID    uuid.UUID `json:"target_id"`
	CommentBody string    `json:"comment_body"`
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), proposals: &proposals{}, ably: &ably{}, gauge: &gauge{},
		now: time.Unix(1_800_000_000, 0),
	}
	w.module = social.New(social.Deps{
		UoW: w.uow, Authenticate: authenticate, Users: users{}, Blocks: blocks{}, Cabals: cabals{}, Members: members{},
		Proposals: w.proposals, Trades: trades{}, Catalog: catalog{}, Realtime: w.ably, Reports: w.gauge,
		Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return w.now },
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func authenticate(_ context.Context, token string) (uuid.UUID, error) {
	id, err := uuid.Parse(token)
	if err != nil {
		return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
	}
	return id, nil
}

func (w *world) send(ctx context.Context, as uuid.UUID, route, body, key string) reply {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, bytes.NewBufferString(body))
	if as != uuid.Nil {
		r.Header.Set("Authorization", "Bearer "+as.String())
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

func (w *world) call(as uuid.UUID, route, body string) reply {
	w.t.Helper()
	w.keys++
	return w.send(w.t.Context(), as, route, body, fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys))
}

func (w *world) mustCall(as uuid.UUID, route, body string) reply {
	w.t.Helper()
	got := w.call(as, route, body)
	if got.Status >= http.StatusBadRequest {
		w.t.Fatalf("%s replied %d %s", route, got.Status, got.Code)
	}
	return got
}

func (w *world) scan(into any, sql string, args ...any) {
	w.t.Helper()
	if err := w.uow.QueryRow(w.t.Context(), sql, args...).Scan(into); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.uow.Exec(w.t.Context(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) newUser(name string) (id uuid.UUID) {
	w.t.Helper()
	w.scan(&id, `INSERT INTO users (privy_user_id, display_name) VALUES ($1, $1) RETURNING id`, name)
	return id
}

func (w *world) newAdmin() uuid.UUID {
	w.t.Helper()
	id := w.newUser("admin")
	w.exec(`UPDATE users SET is_admin = true WHERE id = $1`, id)
	return id
}

func (w *world) newCabal(people ...uuid.UUID) (id uuid.UUID) {
	w.t.Helper()
	w.keys++
	code := strings.NewReplacer("0", "A", "1", "B").Replace(fmt.Sprintf("%08b", w.keys%256))
	w.scan(&id, `INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('The pot', $1, $2, 'open', 'all', 'majority', 3600) RETURNING id`, people[0], code)
	for _, person := range people {
		w.exec(`INSERT INTO cabal_members (cabal_id, user_id, status, joined_at) VALUES ($1, $2, 'active', now())`,
			id, person)
	}
	return id
}

func (w *world) newAsset() (id uuid.UUID) {
	w.t.Helper()
	w.scan(&id, `INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ('AAPLx', 'mint', 8, 'Apple', true) RETURNING id`)
	return id
}

func (w *world) newID() (id uuid.UUID) {
	w.t.Helper()
	w.scan(&id, `SELECT gen_random_uuid()`)
	return id
}

func (w *world) event(eventType string, payload map[string]any) events.Envelope {
	w.t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		w.t.Fatal(err)
	}
	return events.Envelope{ID: w.newID(), Event: events.Event{Type: eventType, Version: 1, Payload: body}}
}

func (w *world) deliver(event events.Envelope) error {
	w.t.Helper()
	isHandled := false
	for _, consumer := range w.module.Consumers {
		if consumer.EventType != event.Type {
			continue
		}
		isHandled = true
		err := w.uow.Do(w.t.Context(), func(tx *db.Tx) error { return consumer.Handle(w.t.Context(), tx, event) })
		if err != nil {
			return err
		}
	}
	if !isHandled {
		w.t.Fatalf("nothing consumes %s", event.Type)
	}
	return nil
}

func (w *world) happen(eventType string, payload map[string]any) {
	w.t.Helper()
	if err := w.deliver(w.event(eventType, payload)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) deliverOutbox(eventType string) {
	w.t.Helper()
	event := events.Envelope{Event: events.Event{Type: eventType, Version: 1}}
	if err := w.uow.QueryRow(w.t.Context(), `SELECT id, payload FROM events WHERE type = $1
		ORDER BY occurred_at DESC LIMIT 1`, eventType).Scan(&event.ID, &event.Payload); err != nil {
		w.t.Fatal(err)
	}
	if err := w.deliver(event); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) newPost(actor uuid.UUID) (id uuid.UUID) {
	w.t.Helper()
	cabal := w.newCabal(actor)
	created := w.event("cabal.created", map[string]any{"cabal_id": cabal})
	created.Actor = events.ByUser(actor)
	if err := w.deliver(created); err != nil {
		w.t.Fatal(err)
	}
	w.scan(&id, `SELECT id FROM feed_items WHERE ref_id = $1`, cabal)
	return id
}

func (w *world) propose(cabal, proposer uuid.UUID) (proposal, postID uuid.UUID) {
	w.t.Helper()
	proposal = w.newID()
	var asset uuid.UUID
	w.scan(&asset, `INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ('TSLAx', $1::text, 8, 'Tesla', false) RETURNING id`, proposal.String())
	w.happen("proposal.created", map[string]any{
		"proposal_id": proposal, "cabal_id": cabal, "proposer_id": proposer, "asset_id": asset,
	})
	w.scan(&postID, `SELECT id FROM feed_items WHERE ref_id = $1`, proposal)
	return proposal, postID
}

func (w *world) comment(as, postID uuid.UUID, text string) uuid.UUID {
	w.t.Helper()
	return w.mustCall(as, "POST /v1/feed/"+postID.String()+"/comments", fmt.Sprintf(`{"body":%q}`, text)).ID
}

func (w *world) say(as, cabal uuid.UUID, text string) uuid.UUID {
	w.t.Helper()
	return w.mustCall(as, "POST /v1/cabals/"+cabal.String()+"/messages", fmt.Sprintf(`{"body":%q}`, text)).ID
}

func (w *world) requireEvents(want ...string) {
	w.t.Helper()
	var got []string
	w.scan(&got, `SELECT coalesce(array_agg(type ORDER BY occurred_at), '{}') FROM events`)
	if !slices.Equal(got, want) {
		w.t.Fatalf("outbox holds %v, want %v", got, want)
	}
}

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) reply) {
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
			got := run(newWorld(t))
			isRefused := got.Status >= http.StatusBadRequest
			if isRefused != (outcome != "ok") || isRefused && got.Code != outcome {
				t.Fatalf("replied %d %q", got.Status, got.Code)
			}
		})
	}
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
