package app_test

import (
	"context"
	"maps"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const (
	usdc  = "USDC"
	stock = "TSLAx"
)

type world struct {
	app.Ledger
	t     *testing.T
	uow   *db.UnitOfWork
	cycle *app.Cycle
	chain *fakeChain

	clockMu sync.Mutex
	clock   time.Time

	name     string
	alice    uuid.UUID
	bob      uuid.UUID
	pot      uuid.UUID
	assetID  uuid.UUID
	proposal uuid.UUID

	price     int64
	unspent   int64
	isPriced  bool
	deposited map[string]bool

	isClockHeld bool
}

func newWorld(t *testing.T, uow *db.UnitOfWork) *world {
	t.Helper()
	w := &world{
		t: t, uow: uow, chain: newFakeChain(), clock: time.Unix(1_800_000_000, 0),
		name: newName(t, uow), price: 3, isPriced: true, deposited: map[string]bool{},
	}
	w.restart()
	w.alice, w.bob = w.newUser(), w.newUser()
	w.pot = w.newPot()
	w.assetID = w.insert(t.Context(), `INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ($1, $1, 8, 'Tesla', true) RETURNING id`, w.name)
	return w
}

func (w *world) restart() { w.cycle = app.NewCycle(w.uow, w, w.now) }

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

func (w *world) Broadcast(ctx context.Context, tx []byte) error { return w.chain.Broadcast(ctx, tx) }

func (w *world) FinalizedHead(ctx context.Context) (contract.FinalizedHead, error) {
	return w.chain.FinalizedHead(ctx)
}

func (w *world) Status(ctx context.Context, signature string, minSlot int64) (contract.Sighting, error) {
	return w.chain.Status(ctx, strings.TrimPrefix(signature, w.name), minSlot)
}

func (w *world) insert(ctx context.Context, sql string, args ...any) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	if err := w.uow.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) newUser() uuid.UUID {
	w.t.Helper()
	return w.insert(w.t.Context(), "INSERT INTO users (privy_user_id) VALUES ($1) RETURNING id", newName(w.t, w.uow))
}

func (w *world) newPot() uuid.UUID {
	w.t.Helper()
	letters := strings.NewReplacer("0", "G", "1", "H", "-", "J").Replace(strings.ToUpper(newName(w.t, w.uow)[:8]))
	return w.insert(w.t.Context(), `INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('pot', $1, $2, 'open', 'all', 'majority', 3600) RETURNING id`, w.alice, letters)
}

func (w *world) newProposal(ctx context.Context, side contract.Side, amount int64) uuid.UUID {
	w.t.Helper()
	return w.insert(ctx, `INSERT INTO proposals (cabal_id, proposer_id, side, asset_id, amount, quote_out_amount,
		quoted_at, threshold_votes, voter_count, slippage_bps, max_trade_bps, expires_at)
		VALUES ($1, $2, $3, $4, $5, 1, now(), 1, 1, 100, 10000, now()) RETURNING id`,
		w.pot, w.alice, side, w.assetID, amount)
}

func (w *world) key(name string) string { return w.name + ":" + name }

func (w *world) balance(owner contract.Owner, account contract.Account, asset string) int64 {
	w.t.Helper()
	balance, err := w.Balance(w.t.Context(), w.uow, owner, account, asset)
	if err != nil {
		w.t.Fatal(err)
	}
	return balance.Big().Int64()
}

type potState struct{ cash, units, shares, value contract.Amount }

func (w *world) potState(ctx context.Context, q db.Querier) (potState, error) {
	balances, err := w.Balances(ctx, q, contract.Cabal(w.pot))
	var pot potState
	for _, b := range balances {
		switch {
		case b.Account == contract.Issued:
			pot.shares = b.Amount.Neg()
		case b.Account != contract.Treasury && b.Account != contract.Venue:
		case b.Asset == usdc:
			pot.cash = pot.cash.Add(b.Amount)
		default:
			pot.units = pot.units.Add(b.Amount)
		}
	}
	pot.value = pot.cash.Add(w.worth(pot.units))
	return pot, err
}

func (w *world) worth(units contract.Amount) contract.Amount {
	value, err := contract.MulDiv(units, contract.NewAmount(w.price), contract.NewAmount(1))
	if err != nil {
		w.t.Fatal(err)
	}
	return value
}

func (w *world) snapshot() map[string]string {
	w.t.Helper()
	got := map[string]string{"landed on chain": strconv.Itoa(w.chain.landedCount())}
	owners := map[string]contract.Owner{
		"alice": contract.User(w.alice), "bob": contract.User(w.bob), "pot": contract.Cabal(w.pot),
	}
	for name, owner := range owners {
		balances, err := w.Balances(w.t.Context(), w.uow, owner)
		if err != nil {
			w.t.Fatal(err)
		}
		for _, b := range balances {
			asset := strings.ReplaceAll(b.Asset, w.pot.String(), "pot")
			got[name+" "+string(b.Account)+" "+asset] = b.Amount.String()
		}
	}
	rows, err := w.uow.Query(w.t.Context(), `
		SELECT replace(o.request_key, $1 || ':', ''), o.status || ' after ' || (
			SELECT coalesce(string_agg(e.type, ',' ORDER BY e.occurred_at), 'no events')
			FROM events e WHERE e.subject = o.id::text AND e.type NOT LIKE '%.submitted')
		FROM money_ops o WHERE starts_with(o.request_key, $1)`, w.name)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, outcome string
		if err := rows.Scan(&key, &outcome); err != nil {
			w.t.Fatal(err)
		}
		got["op "+key] = outcome
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return got
}

func (w *world) requireSame(what string, want, got map[string]string) {
	w.t.Helper()
	if !maps.Equal(want, got) {
		w.t.Fatalf("%s:\nwant %v\ngot  %v", what, want, got)
	}
}

func (w *world) check() {
	w.t.Helper()
	ledgertest.Check(w.t, w.uow)
	for _, user := range []uuid.UUID{w.alice, w.bob} {
		owner := contract.User(user)
		book := w.balance(owner, contract.Wallet, usdc) + w.balance(owner, contract.HeldCash, usdc)
		if chain := w.chain.balance(user.String(), usdc).Big().Int64(); chain != book {
			w.t.Errorf("a person holds %d USDC on chain and %d in the book", chain, book)
		}
	}
	for _, mint := range []string{usdc, stock} {
		var book int64
		for _, account := range []contract.Account{
			contract.Treasury, contract.Venue, contract.Inbound, contract.CashOut, contract.Quarantine,
		} {
			book += w.balance(contract.Cabal(w.pot), account, mint)
		}
		if chain := w.chain.balance(w.pot.String(), mint).Big().Int64(); chain != book {
			w.t.Errorf("the pot holds %d %s on chain and %d in the book", chain, mint, book)
		}
	}
	if w.t.Failed() {
		w.t.FailNow()
	}
}

type happened struct{ name string }

func (h happened) EventType() string { return h.name }
func (happened) EventVersion() int32 { return 1 }

func emit(ctx context.Context, tx *db.Tx, op contract.Op, what string) error {
	event, err := events.New(op.ID.String(), events.BySystem(), happened{string(op.Kind) + "." + what})
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func newName(t *testing.T, q db.Querier) string {
	t.Helper()
	var name string
	must(t, q.QueryRow(t.Context(), "SELECT gen_random_uuid()::text").Scan(&name))
	return name
}
