package app_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledgercontract "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth/authtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter/jupitertest"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	usdc  = "USDC"
	stock = "TSLAx"
	gold  = "GLDx"
)

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	chain   *chain
	jupiter *jupitertest.Swaps
	cabal   *cabal
	market  *market
	privy   *authtest.Privy
	book    ledger.Module
	people  identity.Module
	module  trading.Module
	ana     uuid.UUID
	pot     uuid.UUID
	keys    int

	clockMu sync.Mutex
	clock   time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t:       t,
		uow:     db.New(testkit.DB(t)),
		jupiter: jupitertest.NewSwaps(),
		privy:   authtest.NewPrivy(),
		clock:   time.Now(),
	}
	w.chain = newChain(w.jupiter)
	w.market = &market{w: w, ids: map[uuid.UUID]string{}, state: map[string]app.Tradability{}}
	w.cabal = &cabal{members: map[uuid.UUID]bool{}}
	w.people = identity.New(identity.Deps{
		UoW: w.uow, Privy: w.privy, Log: slog.New(slog.DiscardHandler), Now: w.now, Photos: noPhotos{},
	})
	w.restart()
	w.ana = w.signUp("ana")
	w.pot = w.insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('pot', $1, 'ABCDEFGH', 'open', 'all', 'majority', 3600) RETURNING id`, w.ana)
	w.do(func(tx *db.Tx) error {
		return w.people.Wallets.AttachPotWallet(
			t.Context(),
			tx,
			w.pot,
			auth.Wallet{ID: "pot-wallet", Address: potAddress},
		)
	})
	for _, mint := range []string{stock, gold} {
		id := w.insert(`INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
			VALUES ($1, $1, 8, $1, true) RETURNING id`, mint)
		w.market.ids[id] = mint
		w.jupiter.SetRate(usdc, mint, 1, 3)
		w.jupiter.SetRate(mint, usdc, 3, 1)
	}
	return w
}

func (w *world) restart() {
	w.book = ledger.New(w.uow, w.chain, w.now)
	w.module = trading.New(app.App{
		UoW: w.uow,
		Money: app.Money{
			Store: w.book.Store, Reader: w.book.Reader, Cycle: w.book.Cycle, Chain: w.chain, USDCMint: usdc,
		},
		Proposals: governance{}, Cabals: w.cabal, Market: w.market, TopUps: w.chain, Signer: w.chain,
		Jupiter: w.jupiter, Wallets: w.people.Wallets, People: w.people.Users,
		Log: slog.New(slog.DiscardHandler), Now: w.now,
	}, w.people.Sessions)
}

func (w *world) now() time.Time {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	return w.clock
}

func (w *world) wait(d time.Duration) {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	w.clock = w.clock.Add(d)
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) do(run func(tx *db.Tx) error) {
	w.t.Helper()
	w.must(w.uow.Do(w.t.Context(), run))
}

func (w *world) insert(sql string, args ...any) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	w.must(w.uow.QueryRow(w.t.Context(), sql, args...).Scan(&id))
	return id
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), sql, args...)
	w.must(err)
}

func (w *world) signUp(name string) uuid.UUID {
	w.t.Helper()
	token := w.privy.SignUp(name, auth.Email)
	r := httptest.NewRequestWithContext(w.t.Context(), http.MethodPost, "/v1/auth/sign-in", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w.people.Routes["POST /v1/auth/sign-in"].ServeHTTP(httptest.NewRecorder(), r)
	id, err := w.people.Sessions.Authenticate(w.t.Context(), token)
	w.must(err)
	w.cabal.members[id] = true
	return id
}

func (w *world) seed(mint string, units int64) {
	w.t.Helper()
	w.keys++
	amount := ledgercontract.NewAmount(units)
	w.do(func(tx *db.Tx) error {
		w.must(w.book.Store.LockCabal(w.t.Context(), tx, w.pot))
		op, _, err := w.book.Store.Open(w.t.Context(), tx, ledgercontract.OpenOp{
			Kind: ledgercontract.OpBounce, Status: ledgercontract.Held, RequestKey: "seed:" + strconv.Itoa(w.keys),
			CabalID: w.pot, Asset: mint, Amount: amount,
		})
		w.must(err)
		return w.book.Store.Post(w.t.Context(), tx, ledgercontract.Txn{
			OpID: op.ID, Kind: ledgercontract.BounceDetect, Entries: []ledgercontract.Entry{
				w.entry(ledgercontract.External, mint, -units), w.entry(ledgercontract.Treasury, mint, units),
			},
		})
	})
	w.chain.set(func() { w.chain.balances[mint] = w.chain.balances[mint].Add(amount) })
}

func (w *world) entry(account ledgercontract.Account, mint string, units int64) ledgercontract.Entry {
	return ledgercontract.Entry{
		Owner: ledgercontract.Cabal(w.pot), Account: account, Asset: mint, Amount: ledgercontract.NewAmount(units),
	}
}

func (w *world) propose(side ledgercontract.Side, mint string, amount int64, maxTradeBps int) uuid.UUID {
	w.t.Helper()
	return w.insert(`INSERT INTO proposals (cabal_id, proposer_id, side, asset_id, amount, quote_out_amount,
		quoted_at, threshold_votes, voter_count, slippage_bps, max_trade_bps, expires_at, status, closed_at)
		SELECT $1, $2, $3, id, $4, 1, now(), 1, 1, 100, $5, now(), 'passed', now() FROM assets WHERE mint = $6
		RETURNING id`, w.pot, w.ana, side, amount, maxTradeBps, mint)
}

func (w *world) deliver(ctx context.Context, consumer string, payload events.Payload) error {
	event, err := events.New(w.pot.String(), events.BySystem(), payload)
	if err != nil {
		return err
	}
	handler := w.module.Consumers[consumer]
	if handler.Event != event.Type {
		return errs.New(errs.Internal, consumer+" listens to "+handler.Event)
	}
	return w.uow.Do(ctx, func(tx *db.Tx) error { return handler.Handle(ctx, tx, event) })
}

func (w *world) pass(ctx context.Context, proposalID uuid.UUID) error {
	return w.deliver(ctx, "trading.engine", app.ProposalPassed{ProposalID: proposalID, CabalID: w.pot})
}

func (w *world) poll(ctx context.Context) error {
	for _, name := range []string{"trading.cashout_sell_sweep", "trading.swap_sweep", "trading.swap_confirm"} {
		if err := w.module.Pollers[name](ctx); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) settle() {
	w.t.Helper()
	for range 4 {
		w.must(w.poll(w.t.Context()))
	}
}

func (w *world) buy(amount int64) ledgercontract.Op {
	w.t.Helper()
	proposal := w.propose(ledgercontract.Buy, stock, amount, 10_000)
	w.must(w.pass(w.t.Context(), proposal))
	return w.latest(proposal)
}

func (w *world) latest(proposalID uuid.UUID) ledgercontract.Op {
	w.t.Helper()
	op, isFound, err := w.book.Reader.LatestSwapOf(w.t.Context(), w.uow, proposalID)
	w.must(err)
	if !isFound {
		w.t.Fatal("the proposal has no swap")
	}
	return op
}

func (w *world) op(id uuid.UUID) ledgercontract.Op {
	w.t.Helper()
	op, err := w.book.Reader.Op(w.t.Context(), w.uow, id)
	w.must(err)
	return op
}

func (w *world) code(id uuid.UUID) errs.Code {
	w.t.Helper()
	var detail domain.SwapDetail
	w.must(json.Unmarshal(w.op(id).Detail, &detail))
	return detail.Code
}

func (w *world) requireStatus(id uuid.UUID, want ledgercontract.OpStatus) {
	w.t.Helper()
	if got := w.op(id).Status; got != want {
		w.t.Fatalf("the swap is %s with code %q, want %s", got, w.code(id), want)
	}
}

func (w *world) balance(account ledgercontract.Account, mint string) int64 {
	w.t.Helper()
	amount, err := w.book.Reader.Balance(w.t.Context(), w.uow, ledgercontract.Cabal(w.pot), account, mint)
	w.must(err)
	return amount.Big().Int64()
}

func (w *world) requireBalance(account ledgercontract.Account, mint string, want int64) {
	w.t.Helper()
	if got := w.balance(account, mint); got != want {
		w.t.Fatalf("%s holds %d %s, want %d", account, got, mint, want)
	}
}

func (w *world) check() {
	w.t.Helper()
	ledgertest.Check(w.t, w.uow)
	for _, mint := range []string{usdc, stock, gold} {
		book := w.balance(ledgercontract.Treasury, mint) + w.balance(ledgercontract.Venue, mint) +
			w.balance(ledgercontract.CashOut, mint)
		if onChain := w.chain.balances[mint].Big().Int64(); onChain != book {
			w.t.Errorf("the pot holds %d %s on chain and %d in the book", onChain, mint, book)
		}
	}
	if w.t.Failed() {
		w.t.FailNow()
	}
}

func (w *world) events() []string {
	w.t.Helper()
	var types []string
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT coalesce(array_agg(type ORDER BY occurred_at, type), '{}')
		FROM events WHERE type NOT LIKE 'user.%'`).Scan(&types))
	return types
}

func (w *world) requireEvents(want ...string) {
	w.t.Helper()
	if got := w.events(); !slices.Equal(got, want) {
		w.t.Fatalf("outbox holds %v, want %v", got, want)
	}
}

func (w *world) expireLeases() {
	w.t.Helper()
	w.exec(`UPDATE money_ops SET lease_until = now() - interval '1 minute' WHERE lease_until IS NOT NULL`)
}

func (w *world) pressRetry(ctx context.Context, token string, swapID uuid.UUID, key int) (int, app.Swap, string) {
	w.t.Helper()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/swaps/"+swapID.String()+"/retry", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set(idem.Header, "00000000-0000-4000-8000-"+strconv.Itoa(100_000_000_000+key))
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, r)
	var got struct {
		ID     uuid.UUID               `json:"id"`
		Status ledgercontract.OpStatus `json:"status"`
		Code   string                  `json:"code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		w.t.Errorf("replied %q: %v", recorder.Body, err)
	}
	return recorder.Code, app.Swap{ID: got.ID, Status: got.Status}, got.Code
}

func (w *world) retryCode(token string, swapID uuid.UUID) string {
	w.t.Helper()
	w.keys++
	status, _, code := w.pressRetry(w.t.Context(), token, swapID, w.keys)
	if status == http.StatusAccepted {
		return "ok"
	}
	return code
}

func (w *world) openCashOut(status ledgercontract.OpStatus, slice map[string]int64) uuid.UUID {
	w.t.Helper()
	w.keys++
	ctx := w.t.Context()
	var id uuid.UUID
	w.do(func(tx *db.Tx) error {
		w.must(w.book.Store.LockCabal(ctx, tx, w.pot))
		op, _, err := w.book.Store.Open(ctx, tx, ledgercontract.OpenOp{
			Kind: ledgercontract.OpCashOut, Status: status, RequestKey: "cashout:" + strconv.Itoa(w.keys),
			UserID: w.ana, CabalID: w.pot, Asset: ledgercontract.SharesOf(w.pot), Units: ledgercontract.NewAmount(1),
		})
		w.must(err)
		id = op.ID
		var entries []ledgercontract.Entry
		for mint, units := range slice {
			entries = append(entries,
				w.entry(ledgercontract.Treasury, mint, -units), w.entry(ledgercontract.CashOut, mint, units))
		}
		if len(entries) == 0 {
			return nil
		}
		return w.book.Store.Post(ctx, tx, ledgercontract.Txn{
			OpID: id, Kind: ledgercontract.CashOutStart, Entries: entries,
		})
	})
	return id
}

func (w *world) children(cashOutID uuid.UUID) map[string]ledgercontract.Op {
	w.t.Helper()
	ops, err := w.book.Reader.Children(w.t.Context(), w.uow, cashOutID)
	w.must(err)
	children := map[string]ledgercontract.Op{}
	for _, op := range ops {
		children[op.Asset] = op
	}
	if len(children) != len(ops) {
		w.t.Fatalf("%d sells for %d assets", len(ops), len(children))
	}
	return children
}

type governance struct{}

func (governance) ForExecution(ctx context.Context, tx *db.Tx, id uuid.UUID) (app.Proposal, error) {
	p := app.Proposal{ID: id}
	var amount string
	err := tx.QueryRow(ctx, `SELECT cabal_id, asset_id, side::text, amount::text, slippage_bps, max_trade_bps,
		status = 'passed' FROM proposals WHERE id = $1`, id).
		Scan(&p.CabalID, &p.AssetID, &p.Side, &amount, &p.SlippageBps, &p.MaxTradeBps, &p.IsPassed)
	if err != nil {
		return p, err
	}
	p.Amount, err = ledgercontract.ParseAmount(amount)
	return p, err
}

type cabal struct {
	members  map[uuid.UUID]bool
	isPaused bool
	isBanned bool
	pauses   int
}

func (c *cabal) IsMember(_ context.Context, _ db.Querier, _, userID uuid.UUID) (bool, error) {
	return c.members[userID], nil
}

func (c *cabal) IsPaused(context.Context, db.Querier, uuid.UUID) (bool, error) {
	return c.isPaused, nil
}

func (c *cabal) IsActive(context.Context, db.Querier, uuid.UUID) (bool, error) {
	return !c.isBanned, nil
}

func (*cabal) SlippageBps(context.Context, db.Querier, uuid.UUID) (int32, error) { return 100, nil }

func (c *cabal) PauseForStuckSwap(context.Context, *db.Tx, uuid.UUID) error {
	c.isPaused = true
	c.pauses++
	return nil
}

type market struct {
	w          *world
	ids        map[uuid.UUID]string
	state      map[string]app.Tradability
	isUnpriced bool
}

func (m *market) Asset(ctx context.Context, q db.Querier, id uuid.UUID) (app.Asset, error) {
	return m.ByMint(ctx, q, m.ids[id])
}

func (m *market) ByMint(_ context.Context, _ db.Querier, mint string) (app.Asset, error) {
	state, isSet := m.state[mint]
	if !isSet {
		state = app.Tradable
	}
	return app.Asset{Mint: mint, Tradability: state}, nil
}

func (m *market) Prices(_ context.Context, _ db.Querier, mints []string) (map[string]domain.Price, error) {
	if m.isUnpriced {
		return nil, nil
	}
	prices := map[string]domain.Price{}
	for _, mint := range mints {
		prices[mint] = domain.Price{Micros: big.NewInt(3), Units: big.NewInt(1), At: m.w.now()}
	}
	return prices, nil
}

type noPhotos struct{}

func (noPhotos) Put(context.Context, string, string, []byte) error { return nil }

func (noPhotos) URL(key string) string { return key }
