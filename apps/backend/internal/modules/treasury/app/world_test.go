package app_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/big"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledgermodule "github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/http/apitest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	usdc  = "USDC"
	tesla = "TSLAx"
	apple = "AAPLx"
	coin  = 1_000_000
)

type dbQuerier = db.Querier

type world struct {
	t      *testing.T
	uow    *db.UnitOfWork
	chain  *fakeChain
	book   ledgermodule.Module
	module treasury.Module

	clockMu sync.Mutex
	clock   time.Time

	pot, ana, ben  uuid.UUID
	people         map[string]uuid.UUID
	standing       identity.Standing
	outsider       uuid.UUID
	status         cabal.Status
	isPaused       bool
	price          int64
	oldPrices      map[string]time.Duration
	pricedAt       time.Time
	multiplier     market.Multiplier
	nextMultiplier market.NextMultiplier
	isSaleFailing  bool
	isTradingOff   bool
	keys           int
}

type reply struct {
	IsAccepted bool            `json:"-"`
	Code       errs.Code       `json:"code"`
	ID         uuid.UUID       `json:"id"`
	Op         ledger.OpStatus `json:"status"`
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), chain: newFakeChain(), price: 200 * coin,
		people: map[string]uuid.UUID{}, standing: identity.Active, status: cabal.Active,
		multiplier: market.Multiplier{Num: 1, Den: 1},
	}
	must(t, w.uow.QueryRow(t.Context(), "SELECT now()").Scan(&w.clock))
	w.restart()
	w.ana, w.ben, w.outsider = w.newUser("ana"), w.newUser("ben"), w.newUser("eve")
	must(t, w.uow.QueryRow(t.Context(), `INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('pot', $1, 'ABCDEFGH', 'open', 'all', 'majority', 3600) RETURNING id`, w.ana).Scan(&w.pot))
	w.deposit(w.ana, 1000*coin)
	w.deposit(w.ben, 1000*coin)
	return w
}

func (w *world) newUser(name string) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	must(w.t, w.uow.QueryRow(w.t.Context(),
		"INSERT INTO users (privy_user_id) VALUES ($1) RETURNING id", name).Scan(&id))
	w.people[name] = id
	return id
}

func (w *world) restart() {
	w.book = ledgermodule.New(w.uow, w.chain, w.now)
	w.module = treasury.New(treasury.Deps{
		App: app.App{
			UoW:     w.uow,
			Store:   w.book.Store,
			Reader:  w.book.Reader,
			Cycle:   w.book.Cycle,
			Users:   people{w: w},
			Wallets: wallets{},
			Cabals:  cabals{w: w},
			Members: cabals{w: w},
			Lifecycle: cabals{
				w: w,
			},
			WindDowns: cabals{w: w},
			Catalog:   w,
			Prices:    w,
			Transfers: w.chain,
			Rent:      w.chain,
			USDC:      usdc,
			Log:       slog.New(slog.DiscardHandler),
			Now:       w.now,
		},
		Authenticate: func(_ context.Context, token string) (uuid.UUID, error) {
			if id, isKnown := w.people[token]; isKnown {
				return id, nil
			}
			return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
		},
	})
}

type people struct {
	identity.People
	w *world
}

func (p people) Standing(context.Context, db.Querier, uuid.UUID) (identity.Standing, error) {
	return p.w.standing, nil
}

type (
	cabalReader  = cabal.Cabals
	memberReader = cabal.Members
	cabalCloser  = cabal.Lifecycle
)

type cabals struct {
	cabalReader
	memberReader
	cabalCloser
	w *world
}

func (c cabals) Cabal(_ context.Context, _ db.Querier, id uuid.UUID) (cabal.Cabal, error) {
	return cabal.Cabal{ID: id, Status: c.w.status}, nil
}

func (c cabals) IsPaused(context.Context, db.Querier, uuid.UUID) (bool, error) {
	return c.w.isPaused, nil
}

func (c cabals) IsMember(_ context.Context, _ db.Querier, _, userID uuid.UUID) (bool, error) {
	return userID != c.w.outsider, nil
}

func (c cabals) WindingDown(context.Context, db.Querier) ([]uuid.UUID, error) {
	if c.w.status == cabal.WindingDown {
		return []uuid.UUID{c.w.pot}, nil
	}
	return nil, nil
}

func (cabals) MarkWoundDown(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (bool, error) {
	if !tx.Holds(db.CabalLock, cabalID) {
		return false, errs.New(errs.Internal, "a fund can land while the cabal closes")
	}
	return true, emit(ctx, tx, cabal.CabalWoundDown{CabalID: cabalID})
}

func assetID(mint string) uuid.UUID { return uuid.NewSHA1(uuid.Nil, []byte(mint)) }

func (w *world) ByMint(_ context.Context, _ db.Querier, mints []string) (map[string]market.Asset, error) {
	assets := map[string]market.Asset{}
	for _, mint := range mints {
		assets[mint] = market.Asset{
			ID: assetID(mint), Mint: mint, Decimals: 8,
			Multiplier: w.multiplier, NextMultiplier: w.nextMultiplier,
		}
	}
	return assets, nil
}

func (w *world) Latest(_ context.Context, _ db.Querier, ids []uuid.UUID) (map[uuid.UUID]market.Price, error) {
	at := w.pricedAt
	if at.IsZero() {
		at = w.now()
	}
	prices := map[uuid.UUID]market.Price{}
	for _, id := range ids {
		prices[id] = market.Price{MicrosPerShare: big.NewInt(w.price), At: at}
		for mint, age := range w.oldPrices {
			if id == assetID(mint) {
				prices[id] = market.Price{MicrosPerShare: big.NewInt(w.price), At: w.now().Add(-age)}
			}
		}
	}
	return prices, nil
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

func (w *world) newKey() string {
	w.keys++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys)
}

func (w *world) call(ctx context.Context, who, action, key, body string) reply {
	var got reply
	var answer []byte
	got.IsAccepted, answer = apitest.Post(ctx, w.module.Routes, apitest.Request{
		Path: "/v1/cabals/" + w.pot.String() + "/" + action, Token: who, Key: key, Body: body,
	})
	if err := json.Unmarshal(answer, &got); err != nil {
		w.t.Errorf("%s replied %q: %v", action, answer, err)
	}
	return got
}

func (w *world) fund(who, amount string) reply {
	return w.call(w.t.Context(), who, "fund", w.newKey(), fmt.Sprintf(`{"amount":%q}`, amount))
}

func (w *world) cashOut(who string, shares int64) reply {
	return w.call(w.t.Context(), who, "cashouts", w.newKey(), w.cashOutBody(shares))
}

func (w *world) cashOutBody(shares int64) string {
	value := big.NewRat(w.snapshotValue(), coin).FloatString(6)
	return fmt.Sprintf(`{"shares":"%d","expected_value":%q}`, shares, value)
}

func (w *world) snapshotValue() (value int64) {
	w.t.Helper()
	w.do(func(tx *db.Tx) error {
		snapshot, err := w.module.Pots.Snapshot(w.t.Context(), tx, w.pot)
		if err == nil {
			value = snapshot.Value.Int64()
		}
		return err
	})
	return value
}

func (w *world) do(fn func(tx *db.Tx) error) {
	w.t.Helper()
	must(w.t, w.uow.Do(w.t.Context(), fn))
}

func (w *world) requireAccepted(got reply) reply {
	w.t.Helper()
	if !got.IsAccepted {
		w.t.Fatalf("replied %s", got.Code)
	}
	return got
}

func (w *world) balance(owner ledger.Owner, account ledger.Account, asset string) int64 {
	w.t.Helper()
	amount, err := w.book.Reader.Balance(w.t.Context(), w.uow, owner, account, asset)
	must(w.t, err)
	return amount.Big().Int64()
}

func (w *world) shares(user uuid.UUID) int64 {
	w.t.Helper()
	return w.balance(ledger.User(user), ledger.Shares, ledger.SharesOf(w.pot))
}

func (w *world) cash(user uuid.UUID) int64 {
	w.t.Helper()
	return w.balance(ledger.User(user), ledger.Wallet, usdc)
}

func (w *world) statusOf(opID uuid.UUID) (status ledger.OpStatus, failure errs.Code) {
	w.t.Helper()
	op, err := w.book.Reader.Op(w.t.Context(), w.uow, opID)
	must(w.t, err)
	var detail struct {
		Failure errs.Code `json:"failure"`
	}
	must(w.t, json.Unmarshal(op.Detail, &detail))
	return op.Status, detail.Failure
}

func (w *world) requireStatus(opID uuid.UUID, want ledger.OpStatus) {
	w.t.Helper()
	if got, failure := w.statusOf(opID); got != want {
		w.t.Fatalf("the op is %s (%s), want %s", got, failure, want)
	}
}

func (w *world) deposit(user uuid.UUID, units int64) {
	w.t.Helper()
	amount := ledger.NewAmount(units)
	w.chain.credit(ledger.Delta{Address: addressOf(user), Mint: usdc, Amount: amount})
	w.do(func(tx *db.Tx) error {
		if err := w.book.Store.LockUser(w.t.Context(), tx, user); err != nil {
			return err
		}
		op, _, err := w.book.Store.Open(w.t.Context(), tx, ledger.OpenOp{
			Kind: ledger.OpDeposit, Status: ledger.Credited, RequestKey: "deposit:" + user.String(), UserID: user,
			Asset: usdc, Amount: amount,
		})
		if err != nil {
			return err
		}
		entries := []ledger.Entry{
			{Owner: ledger.User(user), Account: ledger.External, Asset: usdc, Amount: amount.Neg()},
			{Owner: ledger.User(user), Account: ledger.Wallet, Asset: usdc, Amount: amount},
		}
		return w.book.Store.Post(w.t.Context(), tx, ledger.Txn{OpID: op.ID, Kind: ledger.DepositTxn, Entries: entries})
	})
}

func (w *world) events(like string) []string {
	w.t.Helper()
	var types []string
	must(w.t, w.uow.QueryRow(
		w.t.Context(),
		`SELECT coalesce(array_agg(type ORDER BY occurred_at), '{}') FROM events WHERE type LIKE $1`,
		like,
	).Scan(&types))
	return types
}

func (w *world) requireEvents(like string, want ...string) {
	w.t.Helper()
	if got := w.events(like); !slices.Equal(got, want) {
		w.t.Fatalf("outbox holds %v, want %v", got, want)
	}
}

func (w *world) unpublished(ctx context.Context) ([]events.Envelope, error) {
	rows, err := w.uow.Query(ctx, `SELECT id, type, version, subject, payload FROM events
		WHERE published_at IS NULL ORDER BY occurred_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e events.Envelope, err error) {
		return e, row.Scan(&e.ID, &e.Type, &e.Version, &e.Subject, &e.Payload)
	})
}

func (w *world) deliver(ctx context.Context) error {
	batch, err := w.unpublished(ctx)
	if err != nil {
		return err
	}
	for _, e := range batch {
		for _, consumer := range slices.Concat(w.module.Consumers, w.module.Consumers) {
			if !slices.Contains(consumer.Events, e.Type) {
				continue
			}
			if err := consumer.Handle(ctx, e); err != nil {
				return err
			}
		}
		if err := w.markPublished(ctx, e.ID); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) markPublished(ctx context.Context, eventID uuid.UUID) error {
	return w.uow.Do(ctx, func(tx *db.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE events SET published_at = now() WHERE id = $1", eventID)
		return err
	})
}

func (w *world) round(ctx context.Context) error {
	problems := []error{}
	if !w.isTradingOff {
		problems = append(problems, w.runTrading(ctx))
	}
	problems = append(problems, w.deliver(ctx))
	for _, name := range slices.Sorted(maps.Keys(w.module.Pollers)) {
		problems = append(problems, w.module.Pollers[name](ctx))
	}
	return errors.Join(problems...)
}

func (w *world) pass() {
	w.t.Helper()
	w.chain.advance(100)
	w.wait(3 * time.Minute)
	_, err := w.uow.Exec(w.t.Context(),
		"UPDATE money_ops SET lease_until = now() - interval '1 second' WHERE lease_until IS NOT NULL")
	must(w.t, err)
}

func (w *world) settle() {
	w.t.Helper()
	for range 10 {
		must(w.t, w.round(w.t.Context()))
		if w.isWoundDown() {
			w.status = cabal.Closed
		}
		w.pass()
	}
	w.check()
}

func (w *world) isWoundDown() bool { return len(w.events("cabal.wound_down")) > 0 }

func (w *world) check() {
	w.t.Helper()
	ledgertest.Check(w.t, w.uow)
	var book int64
	for _, user := range []uuid.UUID{w.ana, w.ben} {
		book = w.cash(user) + w.balance(ledger.User(user), ledger.HeldCash, usdc)
		w.requireOnChain(user, usdc, book)
	}
	for _, mint := range []string{usdc, tesla, apple} {
		book = 0
		for _, account := range []ledger.Account{ledger.Treasury, ledger.Venue, ledger.Inbound, ledger.CashOut} {
			book += w.balance(ledger.Cabal(w.pot), account, mint)
		}
		w.requireOnChain(w.pot, mint, book)
	}
	if w.t.Failed() {
		w.t.FailNow()
	}
}

func (w *world) requireOnChain(owner uuid.UUID, mint string, book int64) {
	w.t.Helper()
	w.chain.mu.Lock()
	defer w.chain.mu.Unlock()
	if got := w.chain.balances[addressOf(owner)+" "+mint].Big().Int64(); got != book {
		w.t.Errorf("%s holds %d %s on chain and %d in the book", owner, got, mint, book)
	}
}

func listedOutcomes(t *testing.T, flow string) []string {
	t.Helper()
	flows, err := os.OpenRoot("../../../../../../packages/flows/backend")
	must(t, err)
	defer func() { _ = flows.Close() }()
	file, err := flows.Open(flow + ".tsv")
	must(t, err)
	defer func() { _ = file.Close() }()
	rows := csv.NewReader(file)
	rows.Comma = '\t'
	table, err := rows.ReadAll()
	must(t, err)
	return strings.Split(table[1][slices.Index(table[0], "outcomes")], ";")
}

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) errs.Code) {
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
			w := newWorld(t)
			if got := run(w); got != errs.Code(strings.TrimPrefix(outcome, "ok")) {
				t.Fatalf("ended in %q", got)
			}
			w.settle()
		})
	}
}

func emit(ctx context.Context, tx *db.Tx, payload events.Payload) error {
	event, err := events.New("test", events.BySystem(), payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}
