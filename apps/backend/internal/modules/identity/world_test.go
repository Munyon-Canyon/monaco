package identity_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth/authtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type world struct {
	t        *testing.T
	uow      *db.UnitOfWork
	privy    *authtest.Privy
	balances *balances
	photos   *photos
	now      time.Time
	keys     int
	module   identity.Module
	handler  http.Handler
}

type reply struct {
	Status        int       `json:"-"`
	Code          string    `json:"code"`
	ID            uuid.UUID `json:"id"`
	Handle        *string   `json:"handle"`
	DisplayName   string    `json:"display_name"`
	PhotoURL      *string   `json:"photo_url"`
	WalletAddress string    `json:"wallet_address"`
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), privy: authtest.NewPrivy(), balances: &balances{}, photos: &photos{},
		now: time.Unix(1_800_000_000, 0),
	}
	w.module = identity.New(identity.Deps{
		UoW: w.uow, Privy: w.privy, Balances: w.balances, Photos: w.photos,
		Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return w.now },
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func (w *world) send(ctx context.Context, token, route string, body []byte, key string) reply {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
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

func (w *world) call(token, route, body string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), token, route, []byte(body), "")
}

func (w *world) upload(token string, photo []byte, key string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), token, "POST /v1/me/profile-photo", photo, key)
}

func (w *world) newKey() string {
	w.keys++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys)
}

func (w *world) uploadNew(token string) reply {
	w.t.Helper()
	return w.upload(token, tinyPNG(w.t), w.newKey())
}

func (w *world) signUp(name string) (token string) {
	w.t.Helper()
	token = w.privy.SignUp(name, auth.Email)
	w.requireOK(w.call(token, "POST /v1/auth/sign-in", ""))
	return token
}

func (w *world) signUpAdmin() (token string) {
	w.t.Helper()
	token = w.signUp("admin")
	id := w.call(token, "POST /v1/auth/sign-in", "").ID
	w.do(func(tx *db.Tx) error { return w.module.Users.SetAdmin(w.t.Context(), tx, id, true) })
	return token
}

func (w *world) ban(token string, userID uuid.UUID, reason string) reply {
	w.t.Helper()
	return w.order(w.t.Context(), token, "ban", userID, reason)
}

func (w *world) unban(token string, userID uuid.UUID, reason string) reply {
	w.t.Helper()
	return w.order(w.t.Context(), token, "unban", userID, reason)
}

func (w *world) order(ctx context.Context, token, verb string, userID uuid.UUID, reason string) reply {
	w.t.Helper()
	route := "POST /v1/admin/users/" + userID.String() + "/" + verb
	return w.send(ctx, token, route, fmt.Appendf(nil, `{"reason":%q}`, reason), w.newKey())
}

func (w *world) requireDone(got reply) {
	w.t.Helper()
	if got.Status != http.StatusNoContent {
		w.t.Fatalf("replied %d %s", got.Status, got.Code)
	}
}

func (w *world) requireOK(got reply) {
	w.t.Helper()
	if got.Status != http.StatusOK {
		w.t.Fatalf("replied %d %s", got.Status, got.Code)
	}
}

func (w *world) events() []string {
	w.t.Helper()
	var types []string
	if err := w.uow.QueryRow(w.t.Context(),
		`SELECT coalesce(array_agg(type ORDER BY occurred_at), '{}') FROM events`).Scan(&types); err != nil {
		w.t.Fatal(err)
	}
	return types
}

func (w *world) requireEvents(want ...string) {
	w.t.Helper()
	if got := w.events(); !slices.Equal(got, want) {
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

type balances struct {
	holding treasury.Holding
	onRead  func(tx *db.Tx)
}

func (*balances) LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	return tx.Lock(ctx, db.UserLock, userID)
}

func (b *balances) Holding(_ context.Context, tx *db.Tx, userID uuid.UUID) (treasury.Holding, error) {
	if !tx.Holds(db.UserLock, userID) {
		return treasury.Holding{}, errs.New(errs.Internal, "a deposit can land after the balance check")
	}
	if b.onRead != nil {
		b.onRead(tx)
	}
	return b.holding, nil
}

type photos struct {
	isDown bool
	puts   int
}

func (p *photos) Put(context.Context, string, string, []byte) error {
	if p.isDown {
		return io.ErrUnexpectedEOF
	}
	p.puts++
	return nil
}

func (*photos) URL(key string) string { return "https://photos.test/" + key }

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
