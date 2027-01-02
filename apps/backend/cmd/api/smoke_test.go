package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/monaco/monaco/apps/backend/cmd/internal/wire"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	stocks "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns/apnstest"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth/authtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/bus"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko/coingeckotest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter/jupitertest"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	usdc   = "usdc-mint"
	tesla  = "tesla-mint"
	dollar = 1_000_000
)

type outside struct {
	*authtest.Privy
	mu       sync.Mutex
	channels map[string]bool
	captured int
}

func (o *outside) FindOrCreatePotWallet(ctx context.Context, key string) (auth.Wallet, error) {
	return o.FindOrCreateWallet(ctx, "pot:"+key)
}

func (*outside) Put(context.Context, string, string, []byte) error { return nil }

func (*outside) URL(key string) string { return key }

func (*outside) Tokens(context.Context) ([]market.Token, error) {
	return []market.Token{{
		Symbol: "TSLAx", Mint: tesla, Decimals: 8, DisplayName: "Tesla", IsTradable: true,
		Multiplier: stocks.Multiplier{Num: 1, Den: 1},
	}}, nil
}

func (o *outside) Publish(_ context.Context, channel, _ string, _ json.RawMessage) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.channels[channel] = true
	return nil
}

func (o *outside) hasPublished(channel string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.channels[channel]
}

func (*outside) Token(context.Context, uuid.UUID, []string) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (*outside) Revoke(context.Context, uuid.UUID) error { return nil }

func (*outside) SetOpenReports(context.Context, int64) {}

func (o *outside) Capture(context.Context, app.Capture) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.captured++
	return nil
}

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	nats    *nats.Conn
	server  *httptest.Server
	chain   *chain
	outside *outside
	ahead   atomic.Int64
}

func newWorld(t *testing.T) *world {
	t.Helper()
	swaps, prices := jupitertest.NewSwaps(), jupitertest.NewPrices()
	swaps.SetRate(usdc, tesla, 2, 5)
	swaps.SetRate(tesla, usdc, 5, 2)
	prices.Set(tesla, 250*dollar)
	solana := &chain{jupiter: swaps, lamports: map[string]int64{}}
	world := &world{
		t: t, uow: db.New(testkit.DB(t)), nats: testkit.NATS(t), chain: solana,
		outside: &outside{Privy: authtest.NewPrivy(), channels: map[string]bool{}},
	}
	log := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelWarn}))
	backend := wire.New(wire.Config{
		USDC: usdc, UoW: world.uow, Log: log, Now: world.now,
		External: wire.External{
			Privy: world.outside, PotWallets: world.outside, Pictures: world.outside, Chain: solana, Relayer: solana,
			Transfers: solana, Swaps: solana, Jupiter: swaps, Prices: prices, XStocks: world.outside,
			CoinGecko: coingeckotest.NewHistory(), APNS: apnstest.NewApple(), Realtime: world.outside,
			Reports: world.outside, PostHog: world.outside,
		},
	})
	jobs := func(ctx context.Context) ([]poller.Job, error) {
		jobs, err := backend.Jobs(ctx, world.nats)
		for i := range jobs {
			jobs[i].Every = 200 * time.Millisecond
		}
		return jobs, err
	}
	ctx, stop := context.WithCancel(t.Context())
	var worker sync.WaitGroup
	worker.Go(func() { poller.Runner{UoW: world.uow, Log: log}.Run(ctx, jobs) })
	world.server = httptest.NewServer(backend.Routes())
	t.Cleanup(func() {
		world.server.Close()
		stop()
		worker.Wait()
	})
	return world
}

func (w *world) now() time.Time { return time.Now().Add(time.Duration(w.ahead.Load())) }

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) send(who, route, body string, into any) (status int, reply string) {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r, err := http.NewRequestWithContext(w.t.Context(), method, w.server.URL+path, bytes.NewBufferString(body))
	w.must(err)
	r.Header.Set("Authorization", "Bearer "+who)
	r.Header.Set(idem.Header, uuid.NewString())
	response, err := w.server.Client().Do(r)
	w.must(err)
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	w.must(err)
	if into != nil && response.StatusCode < http.StatusMultipleChoices {
		w.must(json.Unmarshal(raw, into))
	}
	return response.StatusCode, strings.TrimSpace(string(raw))
}

func (w *world) ok(who, route, body string, into any) {
	w.t.Helper()
	status, reply := w.send(who, route, body, into)
	w.t.Logf("%s %s %s: %d %s", who, route, body, status, reply)
	if status >= http.StatusMultipleChoices {
		w.t.FailNow()
	}
}

func (w *world) until(what string, isTrue func() bool) {
	w.t.Helper()
	for range 150 {
		if isTrue() {
			w.t.Log("then " + what)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	w.t.Fatalf("never: %s\nops: %s\ndead: %s", what,
		w.text(`SELECT string_agg(concat_ws(' ', kind, status, detail), E'\n') FROM money_ops`),
		w.text(`SELECT string_agg(concat_ws(' ', consumer, error), E'\n') FROM event_deliveries WHERE status = 'dead'`))
}

func (w *world) text(query string, args ...any) string {
	w.t.Helper()
	var value *string
	w.must(w.uow.QueryRow(w.t.Context(), query, args...).Scan(&value))
	if value == nil {
		return ""
	}
	return *value
}

func (w *world) balance(owner ledger.Owner, account ledger.Account, asset string) string {
	w.t.Helper()
	return w.text(`SELECT coalesce(sum(amount), 0)::text FROM balances
		WHERE owner_id = $1 AND account = $2 AND asset = $3`, owner.ID, account, asset)
}

type person struct {
	ID      uuid.UUID `json:"id"`
	Address string    `json:"wallet_address"`
}

func (w *world) signUp(name string, deposit int64) person {
	w.t.Helper()
	w.outside.SignUp(name, auth.Apple, auth.Email, auth.Phone)
	var who person
	w.ok(name, "POST /v1/auth/sign-in", "", &who)
	w.ok(name, "PUT /v1/me/handle", `{"handle":"`+name+`"}`, nil)
	tx, err := w.chain.sign(transaction{Moves: pay("bank", who.Address, usdc, ledger.NewAmount(deposit))})
	w.must(err)
	w.must(w.chain.Broadcast(w.t.Context(), tx.Bytes))
	w.until(name+"'s deposit is credited", func() bool {
		return w.balance(ledger.User(who.ID), ledger.Wallet, usdc) != "0"
	})
	return who
}

func TestFromSignInToCashOut(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.signUp("ana", 20*dollar), w.signUp("ben", 20*dollar)

	var cabal struct {
		ID       uuid.UUID `json:"id"`
		JoinCode string    `json:"join_code"`
	}
	w.ok("ana", "POST /v1/cabals", `{"name":"Smoke test","join_mode":"open","voter_mode":"all",
		"threshold":"majority","proposal_expiry_seconds":3600}`, &cabal)
	w.ok("ben", "POST /v1/join-codes/"+cabal.JoinCode+"/join", "", nil)
	path := "/v1/cabals/" + cabal.ID.String()
	pot := ledger.Cabal(cabal.ID)
	w.ok("ana", "POST "+path+"/fund", `{"amount":"10"}`, nil)
	w.ok("ben", "POST "+path+"/fund", `{"amount":"10"}`, nil)
	w.until("both funds are in the pot", func() bool { return w.balance(pot, ledger.Treasury, usdc) == "20000000" })

	w.until("an operator lists the synced stock", func() bool {
		listed, err := w.uow.Exec(t.Context(), `UPDATE assets SET verified_at = now(), enabled = true`)
		w.must(err)
		return listed.RowsAffected() == 1
	})
	w.until("the stock has a price", func() bool {
		return w.text(`SELECT count(*)::text FROM value_points WHERE subject_kind = 'asset'`) != "0"
	})
	var proposal struct {
		ID uuid.UUID `json:"id"`
	}
	asset := w.text(`SELECT id::text FROM assets WHERE mint = $1`, tesla)
	w.ok("ana", "POST "+path+"/proposals", `{"side":"buy","asset_id":"`+asset+`","amount":"5000000"}`, &proposal)
	w.ok("ben", "POST /v1/proposals/"+proposal.ID.String()+"/votes", `{"choice":"yes"}`, nil)
	w.until("the trade filled", func() bool { return w.balance(pot, ledger.Treasury, tesla) != "0" })
	bought := w.balance(pot, ledger.Treasury, tesla)

	feed := ""
	t.Cleanup(func() { t.Log("the feed: " + feed) })
	w.until("the trade is in the feed", func() bool {
		_, feed = w.send("ben", "GET /v1/feed", "", nil)
		return strings.Contains(feed, `"trade":{"side":"buy","amount_in":"5000000","amount_out":"`+bought+`"}`) &&
			strings.Contains(feed, `"asset_id":"`+asset+`"`)
	})
	w.ahead.Store(int64(time.Minute))
	w.until("the leaderboard shows the trade's cost", func() bool {
		_, board := w.send("ana", "GET /v1/leaderboards/cabals?range=ALL", "", nil)
		return strings.Contains(board, `"value":"19950000","gain":"-50000"`) && w.outside.hasPublished("leaderboard")
	})
	w.ok("ana", "GET /v1/leaderboards/cabals?range=ALL", "", nil)
	w.ok("ana", "GET "+path+"/leaderboard?range=ALL", "", nil)

	shares := w.balance(ledger.User(ben.ID), ledger.Shares, ledger.SharesOf(cabal.ID))
	w.ok("ben", "POST "+path+"/cashouts", `{"shares":"`+shares+`","expected_value":"20"}`, nil)
	w.until("the cash-out is paid", func() bool {
		return w.text(`SELECT status::text FROM money_ops WHERE kind = 'cash_out'`) == "completed"
	})
	w.requireBooksMatchTheChain(pot, ana, ben)
	w.until("every event reached every consumer", func() bool {
		return w.text(`SELECT count(*)::text FROM events WHERE published_at IS NULL`) == "0" && w.isBusQuiet()
	})
	if dead := w.text(`SELECT string_agg(consumer || ': ' || error, E'\n') FROM event_deliveries
		WHERE status = 'dead'`); dead != "" {
		t.Errorf("dead letters:\n%s", dead)
	}
	w.ok("ben", "DELETE "+path+"/members/me", "", nil)
}

func (w *world) isBusQuiet() bool {
	w.t.Helper()
	js, err := jetstream.New(w.nats)
	w.must(err)
	stream, err := js.Stream(w.t.Context(), bus.Stream)
	w.must(err)
	isFound, isQuiet := false, true
	list := stream.ListConsumers(w.t.Context())
	for consumer := range list.Info() {
		isFound = true
		isQuiet = isQuiet && consumer.NumPending == 0 && consumer.NumAckPending == 0
	}
	w.must(list.Err())
	return isFound && isQuiet
}

func (w *world) requireBooksMatchTheChain(pot ledger.Owner, people ...person) {
	w.t.Helper()
	require := func(owner ledger.Owner, account ledger.Account, address, mint string) {
		w.t.Helper()
		onChain, err := w.chain.TokenBalance(w.t.Context(), address, mint)
		w.must(err)
		booked := w.balance(owner, account, mint)
		w.t.Logf("%s holds %s %s, booked %s", address, onChain, mint, booked)
		if booked != onChain.String() {
			w.t.Errorf("the books say %s", booked)
		}
	}
	for _, who := range people {
		require(ledger.User(who.ID), ledger.Wallet, who.Address, usdc)
	}
	address := w.text(`SELECT address FROM wallets WHERE cabal_id = $1`, pot.ID)
	require(pot, ledger.Treasury, address, usdc)
	require(pot, ledger.Treasury, address, tesla)
	if supply := w.text(`SELECT coalesce(sum(amount), 0)::text FROM ledger_entries`); supply != "0" {
		w.t.Errorf("the ledger is out of balance by %s", supply)
	}
}
