package cabal_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app/apptest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const terms = `"voter_mode":"all","threshold":"majority","proposal_expiry_seconds":86400`

type world struct {
	t        *testing.T
	uow      *db.UnitOfWork
	people   *apptest.People
	blocks   apptest.Blocks
	pots     *apptest.PotWallets
	treasury *apptest.Treasury
	pictures *apptest.Pictures
	now      time.Time
	keys     int
	module   cabal.Module
	handler  http.Handler
}

type reply struct {
	Status      int       `json:"-"`
	Code        string    `json:"code"`
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	PictureURL  *string   `json:"picture_url"`
	CreatorID   uuid.UUID `json:"creator_id"`
	JoinCode    string    `json:"join_code"`
	Threshold   string    `json:"threshold"`
	SlippageBps int32     `json:"slippage_bps"`
	MemberCount int64     `json:"member_count"`
	Joined      string    `json:"-"`
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), people: apptest.NewPeople(),
		blocks: apptest.Blocks{Blocked: map[uuid.UUID]bool{}},
		pots:   &apptest.PotWallets{}, treasury: &apptest.Treasury{IsPriced: true}, pictures: &apptest.Pictures{},
		now: time.Unix(1_800_000_000, 0),
	}
	w.module = cabal.New(cabal.Deps{
		UoW: w.uow, Authenticate: w.people.Authenticate, People: w.people, Admins: w.people, Blocks: w.blocks,
		Wallets: apptest.Wallets{}, PotWallets: w.pots, Balances: w.treasury, Pots: w.treasury, Pictures: w.pictures,
		GlobalPause: apptest.GlobalPause{}, Log: slog.New(slog.DiscardHandler),
		Now: func() time.Time { return w.now },
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func (w *world) send(ctx context.Context, who, route, body, key string) reply {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+who)
	r.Header.Set(idem.Header, key)
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, r)
	got := reply{Status: recorder.Code}
	if recorder.Body.Len() > 0 {
		var joined struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(recorder.Body.Bytes(), &got) != nil || json.Unmarshal(recorder.Body.Bytes(), &joined) != nil {
			w.t.Errorf("%s replied %q", route, recorder.Body)
		}
		got.Joined = joined.Status
	}
	return got
}

func (w *world) newKey() string {
	w.keys++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys)
}

func (w *world) call(who, route, body string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, route, body, w.newKey())
}

func (w *world) ok(who, route, body string) reply {
	w.t.Helper()
	got := w.call(who, route, body)
	if got.Status >= http.StatusBadRequest {
		w.t.Fatalf("%s by %s replied %d %s", route, who, got.Status, got.Code)
	}
	return got
}

func (w *world) signUp(handle string) uuid.UUID {
	w.t.Helper()
	return w.people.SignUp(w.t, w.uow, handle)
}

func (w *world) signUpAdmin() {
	w.t.Helper()
	_ = w.people.SetAdmin(w.t.Context(), nil, w.signUp("admin"), true)
}

func (w *world) create(joinMode string) reply {
	w.t.Helper()
	w.signUp("ana")
	return w.ok("ana", "POST /v1/cabals", createBody(joinMode))
}

func createBody(joinMode string) string {
	return fmt.Sprintf(`{"name":"Tech bulls","join_mode":%q,%s}`, joinMode, terms)
}

func (w *world) join(who string, made reply) uuid.UUID {
	w.t.Helper()
	id := w.signUp(who)
	w.ok(who, "POST /v1/join-codes/"+made.JoinCode+"/join", "")
	return id
}

func (w *world) ban(made reply) {
	w.t.Helper()
	w.signUpAdmin()
	w.ok("admin", "POST /v1/admin/cabals/"+made.ID.String()+"/ban", `{"reason":"fraud"}`)
}

func (w *world) exec(sql string) {
	w.t.Helper()
	if _, err := w.uow.Exec(w.t.Context(), sql); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) text(sql string, args ...any) string {
	w.t.Helper()
	var got string
	if err := w.uow.QueryRow(w.t.Context(), sql, args...).Scan(&got); err != nil {
		w.t.Fatal(err)
	}
	return got
}

func (w *world) requireMembers(made reply, want string) {
	w.t.Helper()
	if got := w.text(`SELECT coalesce(string_agg(handle || ' ' || role || ' ' || status, ', ' ORDER BY handle), '')
		FROM cabal_members JOIN users ON users.id = user_id WHERE cabal_id = $1`, made.ID); got != want {
		w.t.Fatalf("members are %q, want %q", got, want)
	}
}

func (w *world) requireEvents(want ...string) {
	w.t.Helper()
	if got := w.text(
		`SELECT coalesce(string_agg(type, ' ' ORDER BY occurred_at), '') FROM events`,
	); got != strings.Join(
		want,
		" ",
	) {
		w.t.Fatalf("outbox holds %q, want %v", got, want)
	}
}

func tinyPNG(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return out.String()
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

func fill(route string, made reply) string {
	return strings.NewReplacer("{id}", made.ID.String(), "{code}", made.JoinCode).Replace(route)
}
