package governance_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const dollar = int64(1_000_000)

type (
	cabalReader  = cabal.Cabals
	memberReader = cabal.Members
	peopleReader = identity.Users
)

type world struct {
	market.Assets
	cabalReader
	memberReader
	peopleReader

	t           *testing.T
	uow         *db.UnitOfWork
	module      governance.Module
	handler     http.Handler
	now         time.Time
	keys        int
	users       map[string]uuid.UUID
	outsiders   []uuid.UUID
	nonVoters   []uuid.UUID
	cabal       uuid.UUID
	asset       uuid.UUID
	rules       cabal.Rules
	tradability market.Tradability
	price       market.Price
	pot         treasury.PotSnapshot
	quoteOut    *big.Int
	quoteErr    error
	onQuote     func()
	liveSwapOf  uuid.UUID
	swapErr     error
}

type vote struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Choice      string    `json:"choice"`
}

type reply struct {
	HTTPStatus int              `json:"-"`
	Code       string           `json:"code"`
	ID         uuid.UUID        `json:"id"`
	Amount     string           `json:"amount"`
	Status     contract.Status  `json:"status"`
	VotedCount int32            `json:"voted_count"`
	MyChoice   *string          `json:"my_choice"`
	Totals     *contract.Totals `json:"totals"`
	Votes      []vote           `json:"votes"`
}

func newWorld(t *testing.T, people ...string) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), now: time.Unix(1_800_000_000, 0), users: map[string]uuid.UUID{},
		rules:       cabal.Rules{ProposalExpirySeconds: 3600, SlippageBps: 100, MaxTradeBps: 5000},
		tradability: market.Tradable, quoteOut: big.NewInt(49_000_000),
	}
	for _, name := range people {
		w.users[name] = w.insert(`INSERT INTO users (privy_user_id, display_name) VALUES ($1, $1)`, name)
	}
	w.cabal = w.insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('Chip fans', $1, 'ABCDEFGH', 'open', 'all', 'majority', 3600)`, w.users[people[0]])
	w.asset = w.insert(`INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ('NVDAx', 'mint', 8, 'NVIDIA', true)`)
	w.price = market.Price{MicrosPerShare: big.NewInt(200 * dollar), At: w.now}
	w.pot = treasury.PotSnapshot{
		Treasury: map[string]*big.Int{"usdc": big.NewInt(600 * dollar), "mint": big.NewInt(200_000_000)},
		Value:    big.NewInt(1000 * dollar), IsPriced: true,
	}
	w.module = governance.New(governance.Deps{
		App: app.App{
			UoW:     w.uow,
			Users:   w,
			Cabals:  w,
			Members: w,
			Assets:  w,
			Prices:  w,
			Quotes:  w,
			Swaps:   w,
			Pots:    w,
			USDC:    "usdc",
			Now:     func() time.Time { return w.now },
		},
		Authenticate: func(_ context.Context, token string) (uuid.UUID, error) {
			id, isKnown := w.users[token]
			if !isKnown {
				return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
			}
			return id, nil
		},
		Log: slog.New(slog.DiscardHandler),
	})
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.handler = mux
	return w
}

func (w *world) insert(sql string, args ...any) (id uuid.UUID) {
	w.t.Helper()
	w.must(w.uow.QueryRow(w.t.Context(), sql+" RETURNING id", args...).Scan(&id))
	return id
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), sql, args...)
	w.must(err)
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) newKey() string {
	w.keys++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys)
}

func (w *world) send(ctx context.Context, who, route, body, key string) reply {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+who)
	r.Header.Set(idem.Header, key)
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, r)
	got := reply{HTTPStatus: recorder.Code}
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
			w.t.Errorf("%s replied %q: %v", route, recorder.Body, err)
		}
	}
	return got
}

func (w *world) proposeWith(who, body, key string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, "POST /v1/cabals/"+w.cabal.String()+"/proposals", body, key)
}

func (w *world) order(side string, amount int64) string {
	return fmt.Sprintf(`{"side":%q,"asset_id":%q,"amount":"%d"}`, side, w.asset, amount)
}

func (w *world) propose(who string) reply {
	w.t.Helper()
	return w.proposeWith(who, w.order("buy", 100*dollar), w.newKey())
}

func (w *world) proposed(who string) uuid.UUID {
	w.t.Helper()
	return w.ok(w.propose(who)).ID
}

func (w *world) vote(who string, proposal uuid.UUID, choice string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, "POST /v1/proposals/"+proposal.String()+"/votes",
		fmt.Sprintf(`{"choice":%q}`, choice), w.newKey())
}

func (w *world) votes(who string, proposal uuid.UUID) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, "GET /v1/proposals/"+proposal.String()+"/votes", "", "")
}

func (w *world) withdraw(who string, proposal uuid.UUID) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, "DELETE /v1/proposals/"+proposal.String(), "", "")
}

func (w *world) void(who string, proposal uuid.UUID, reason string) reply {
	w.t.Helper()
	return w.send(w.t.Context(), who, "POST /v1/admin/proposals/"+proposal.String()+"/void",
		fmt.Sprintf(`{"reason":%q}`, reason), w.newKey())
}

func (w *world) ok(got reply) reply {
	w.t.Helper()
	if got.HTTPStatus >= http.StatusBadRequest {
		w.t.Fatalf("replied %d %s", got.HTTPStatus, got.Code)
	}
	return got
}

func (w *world) ban(who string) {
	w.exec(`UPDATE users SET banned_at = now() WHERE id = $1`, w.users[who])
}

func (w *world) pastExpiry(proposal uuid.UUID) {
	w.exec(`UPDATE proposals SET expires_at = now() - interval '1 second' WHERE id = $1`, proposal)
}

func (w *world) deliver(consumer, eventType string, payload any) error {
	w.t.Helper()
	body, err := json.Marshal(payload)
	w.must(err)
	event := events.Envelope{Event: events.Event{Type: eventType, Version: 1, Payload: body}}
	return w.uow.Do(w.t.Context(), func(tx *db.Tx) error {
		return w.module.Consumers[consumer].Handle(w.t.Context(), tx, event)
	})
}

func (w *world) trade(event string, proposal uuid.UUID) {
	w.t.Helper()
	w.must(w.deliver("governance.trade_outcome", event, map[string]any{"proposal_id": proposal}))
}

func (w *world) requireStatus(proposal uuid.UUID, want contract.Status) {
	w.t.Helper()
	got, err := w.module.Proposals.Proposal(w.t.Context(), w.uow, proposal)
	w.must(err)
	if got.Status != want {
		w.t.Fatalf("the proposal is %s, want %s", got.Status, want)
	}
}

func (w *world) requireEvents(want ...string) {
	w.t.Helper()
	var got []string
	w.must(w.uow.QueryRow(w.t.Context(),
		`SELECT coalesce(array_agg(type ORDER BY occurred_at), '{}') FROM events`).Scan(&got))
	if !slices.Equal(got, want) {
		w.t.Fatalf("outbox holds %v, want %v", got, want)
	}
}

func (w *world) untilBlocked(lockTypes ...string) error {
	ctx, cancel := context.WithTimeout(w.t.Context(), 10*time.Second)
	defer cancel()
	for {
		var isWaiting bool
		err := w.uow.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE a.datname = current_database() AND l.locktype = ANY($1) AND NOT l.granted)`, lockTypes).Scan(&isWaiting)
		if err != nil || isWaiting {
			return err
		}
	}
}

func (w *world) countEvents(eventType string) (count int) {
	w.t.Helper()
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT count(*) FROM events WHERE type = $1`, eventType).Scan(&count))
	return count
}

func (w *world) Profiles(
	ctx context.Context, q db.Querier, ids []uuid.UUID,
) (map[uuid.UUID]identity.Profile, error) {
	profiles := map[uuid.UUID]identity.Profile{}
	for name, id := range w.users {
		if slices.Contains(ids, id) {
			standing, err := w.Standing(ctx, q, id)
			if err != nil {
				return nil, err
			}
			profiles[id] = identity.Profile{ID: id, DisplayName: name, Standing: standing}
		}
	}
	return profiles, nil
}

func (*world) Standing(ctx context.Context, q db.Querier, id uuid.UUID) (identity.Standing, error) {
	var isBanned bool
	err := q.QueryRow(ctx, `SELECT banned_at IS NOT NULL FROM users WHERE id = $1`, id).Scan(&isBanned)
	if isBanned {
		return identity.Banned, err
	}
	return identity.Active, err
}

func (w *world) IsAdmin(_ context.Context, _ db.Querier, id uuid.UUID) (bool, error) {
	return id == w.users["admin"], nil
}

func (w *world) Cabal(context.Context, db.Querier, uuid.UUID) (cabal.Cabal, error) {
	return cabal.Cabal{Rules: w.rules}, nil
}

func (w *world) IsMember(_ context.Context, _ db.Querier, cabalID, userID uuid.UUID) (bool, error) {
	return cabalID == w.cabal && !slices.Contains(w.outsiders, userID) && userID != w.users["admin"], nil
}

func (w *world) VoterSet(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]uuid.UUID, error) {
	var voters []uuid.UUID
	for _, id := range w.users {
		isMember, err := w.IsMember(ctx, q, cabalID, id)
		if err != nil {
			return nil, err
		}
		if isMember && !slices.Contains(w.nonVoters, id) {
			voters = append(voters, id)
		}
	}
	return voters, nil
}

func (w *world) Asset(_ context.Context, _ db.Querier, id uuid.UUID) (market.Asset, error) {
	if id != w.asset {
		return market.Asset{}, errs.NewCode(errs.NotFound, market.AssetNotFound, "no such asset")
	}
	one := market.Multiplier{Num: 1, Den: 1}
	return market.Asset{Mint: "mint", Decimals: 8, Multiplier: one, Tradability: w.tradability}, nil
}

func (w *world) Latest(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]market.Price, error) {
	return map[uuid.UUID]market.Price{w.asset: w.price}, nil
}

func (w *world) Quote(context.Context, string, trading.Side, *big.Int) (trading.Quote, error) {
	if w.onQuote != nil {
		w.onQuote()
	}
	return trading.Quote{OutAmount: w.quoteOut, At: w.now}, w.quoteErr
}

func (w *world) HasLiveSwapFor(_ context.Context, _ *db.Tx, proposalID uuid.UUID) (bool, error) {
	return w.liveSwapOf == proposalID, w.swapErr
}

func (*world) LockCabal(ctx context.Context, tx *db.Tx, id uuid.UUID) error {
	return tx.Lock(ctx, db.CabalLock, id)
}

func (w *world) Snapshot(context.Context, *db.Tx, uuid.UUID) (treasury.PotSnapshot, error) {
	return w.pot, nil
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
			got := run(newWorld(t, "ana", "ben", "cat", "admin"))
			isRefused := got.HTTPStatus >= http.StatusBadRequest
			if isRefused != (outcome != "ok") || isRefused && got.Code != outcome {
				t.Fatalf("replied %d %q", got.HTTPStatus, got.Code)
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
