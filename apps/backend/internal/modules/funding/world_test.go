package funding_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/fundingtest"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity"
	identitycontract "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	usdc          = "USDC"
	stock         = "TSLAx"
	junk          = "JUNK"
	webhookSecret = "provider-secret"
)

type person struct {
	id      uuid.UUID
	address string
}

type world struct {
	t      *testing.T
	uow    *db.UnitOfWork
	chain  *fundingtest.Chain
	book   ledger.Module
	module funding.Module
	app    app.App
	routes http.Handler

	clockMu sync.Mutex
	clock   time.Time
	started time.Time

	keys    int
	people  byte
	ana     person
	pot     person
	outside string
	alerts  *bytes.Buffer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), chain: fundingtest.NewChain(),
		outside: fundingtest.Address(200), alerts: &bytes.Buffer{},
	}
	stockID := w.insert(`INSERT INTO assets
		(symbol, mint, decimals, display_name, ui_multiplier_num, ui_multiplier_den, issuer_tradable)
		VALUES ('TSLAx', $1, 8, 'Tesla', 2, 1, true) RETURNING id`, stock)
	w.insert(`INSERT INTO value_points (subject_kind, subject_id, ts, value)
		VALUES ('asset', $1, now(), 125000000) RETURNING subject_id`, stockID)
	must(t, w.uow.QueryRow(t.Context(), `SELECT now()`).Scan(&w.started))
	w.clock = w.started
	w.restart()
	w.ana = w.newPerson()
	w.pot = w.newPot()
	return w
}

func (w *world) restart() {
	log := slog.New(slog.NewTextHandler(w.alerts, &slog.HandlerOptions{Level: slog.LevelError}))
	w.book = ledger.New(w.uow, w.chain, w.now)
	wallets := identity.New(identity.Deps{UoW: w.uow, Now: w.now, Log: log}).Wallets
	pauses := cabal.New(cabal.Deps{UoW: w.uow, Now: w.now, Log: log}).Lifecycle
	stocks := market.New(market.Deps{UoW: w.uow, Now: w.now, Log: log})
	deps := funding.Deps{
		UoW:           w.uow,
		Authenticate:  w.authenticate,
		Ledger:        w.book.Store,
		Reader:        w.book.Reader,
		Cycle:         w.book.Cycle,
		Wallets:       wallets,
		Chain:         w.chain,
		Signer:        w.chain,
		Assets:        stocks.Assets,
		Prices:        stocks.Prices,
		Pauses:        pauses,
		USDC:          usdc,
		WebhookSecret: webhookSecret,
		Log:           log,
		Now:           w.now,
		Wait:          w.waitForBlocks,
	}
	w.module = funding.New(deps)
	w.app = app.App{
		UoW:     w.uow,
		Ledger:  w.book.Store,
		Reader:  w.book.Reader,
		Cycle:   w.book.Cycle,
		Wallets: wallets,
		Chain:   w.chain,
		Signer:  w.chain,
		Assets:  stocks.Assets,
		Prices:  stocks.Prices,
		Pauses:  pauses,
		USDC:    usdc,
		Log:     log,
		Now:     w.now,
		Wait:    w.waitForBlocks,
		Memory:  app.NewMemory(),
	}
	mux := http.NewServeMux()
	for pattern, handler := range w.module.Routes {
		mux.Handle(pattern, handler)
	}
	w.routes = mux
}

func (w *world) now() time.Time {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	return w.clock
}

func (w *world) pass(d time.Duration) {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	w.clock = w.clock.Add(d)
}

func (w *world) waitForBlocks(context.Context, time.Duration) error {
	w.chain.Advance(20)
	w.pass(10 * time.Second)
	return nil
}

func (w *world) insert(sql string, args ...any) (id uuid.UUID) {
	w.t.Helper()
	must(w.t, w.uow.QueryRow(w.t.Context(), sql, args...).Scan(&id))
	return id
}

func (w *world) newPerson() person {
	w.t.Helper()
	w.people++
	p := person{address: fundingtest.Address(w.people)}
	p.id = w.insert(`INSERT INTO users (privy_user_id) VALUES ($1) RETURNING id`, p.address)
	w.insert(`INSERT INTO wallets (owner_kind, user_id, privy_wallet_id, address)
		VALUES ('user', $1, $2, $2) RETURNING id`, p.id, p.address)
	return p
}

func (w *world) newPot() person {
	w.t.Helper()
	w.people++
	p := person{address: fundingtest.Address(w.people)}
	p.id = w.insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('The pot', $1, $2, 'open', 'all', 'majority', 3600) RETURNING id`,
		w.ana.id, "ABCDEF"+string([]byte{'G' + w.people/10, 'P' + w.people%10}))
	w.insert(`INSERT INTO wallets (owner_kind, cabal_id, privy_wallet_id, address)
		VALUES ('cabal', $1, $2, $2) RETURNING id`, p.id, p.address)
	return p
}

func (w *world) wallet(p person) identitycontract.Wallet {
	w.t.Helper()
	wallet, isFound, err := w.app.Wallets.ByAddress(w.t.Context(), w.uow, p.address)
	must(w.t, err)
	if !isFound {
		w.t.Fatal("no such wallet")
	}
	return wallet
}

func (w *world) token(p person, age time.Duration) string {
	payload := fmt.Sprintf(`{"sub":%q,"iat":%d}`, p.id, w.now().Add(-age).Unix())
	return "header." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
}

func (*world) authenticate(_ context.Context, token string) (uuid.UUID, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
	}
	var claims struct {
		Subject uuid.UUID `json:"sub"`
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	return claims.Subject, errors.Join(err, json.Unmarshal(payload, &claims))
}

type reply struct {
	Status          int       `json:"-"`
	Code            string    `json:"code"`
	ID              uuid.UUID `json:"id"`
	State           string    `json:"status"`
	Amount          string    `json:"amount"`
	Failure         string    `json:"failure"`
	LinkToken       string    `json:"link_token"`
	WalletAddress   string    `json:"wallet_address"`
	AuthorizationID uuid.UUID `json:"authorization_id"`
}

func (r reply) outcome() string {
	if r.Status < http.StatusBadRequest {
		return "ok"
	}
	return r.Code
}

func (w *world) newKey() string {
	w.keys++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", w.keys)
}

func (w *world) send(ctx context.Context, bearer, route, key string, body any) reply {
	w.t.Helper()
	encoded, err := json.Marshal(body)
	must(w.t, err)
	method, path, _ := strings.Cut(route, " ")
	r := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(encoded))
	r.Header.Set("Authorization", bearer)
	r.Header.Set(idem.Header, key)
	recorder := httptest.NewRecorder()
	w.routes.ServeHTTP(recorder, r)
	got := reply{Status: recorder.Code}
	if recorder.Body.Len() > 0 {
		must(w.t, json.Unmarshal(recorder.Body.Bytes(), &got))
	}
	return got
}

func (w *world) call(p person, route string, body any) reply {
	w.t.Helper()
	return w.send(w.t.Context(), "Bearer "+w.token(p, time.Minute), route, w.newKey(), body)
}

func (w *world) webhook(ctx context.Context, secret string, owners ...string) reply {
	w.t.Helper()
	type change struct {
		UserAccount string `json:"userAccount"`
	}
	type account struct {
		Account             string   `json:"account"`
		TokenBalanceChanges []change `json:"tokenBalanceChanges"`
	}
	type report struct {
		AccountData []account `json:"accountData"`
	}
	data := make([]account, 0, len(owners))
	for _, owner := range owners {
		data = append(data, account{fundingtest.TokenAccount(owner, usdc), []change{{owner}}})
	}
	return w.send(ctx, secret, "POST /v1/webhooks/solana", "", []report{{data}})
}

type payout map[string]any

func (w *world) authorize(p person, amount, to string) reply {
	w.t.Helper()
	return w.call(p, "POST /v1/me/withdrawals/authorizations", payout{"amount": amount, "address": to})
}

func (w *world) withdraw(p person, amount, to string) reply {
	w.t.Helper()
	authorized := w.authorize(p, amount, to)
	if authorized.outcome() != "ok" {
		return authorized
	}
	return w.redeem(p, amount, to, authorized.AuthorizationID)
}

func (w *world) redeem(p person, amount, to string, authorizationID uuid.UUID) reply {
	w.t.Helper()
	return w.call(p, "POST /v1/me/withdrawals", payout{
		"amount": amount, "address": to, "authorization_id": authorizationID,
	})
}

func (w *world) deposit(p person, micros int64) {
	w.t.Helper()
	w.chain.Pay("faucet", p.address, usdc, micros)
	must(w.t, w.app.CreditDeposit(w.t.Context(), w.wallet(p)))
}

func (w *world) relay(ctx context.Context) error {
	for {
		batch, err := w.unpublished(ctx)
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, event := range batch {
			if err := w.deliver(ctx, event); err != nil {
				return err
			}
		}
	}
}

func (w *world) unpublished(ctx context.Context) ([]events.Envelope, error) {
	rows, err := w.uow.Query(ctx, `SELECT id, type, version, subject, payload FROM events
		WHERE published_at IS NULL ORDER BY occurred_at, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e events.Envelope, err error) {
		err = row.Scan(&e.ID, &e.Type, &e.Version, &e.Subject, &e.Payload)
		return e, err
	})
}

func (w *world) deliver(ctx context.Context, event events.Envelope) error {
	for _, consumer := range w.module.Consumers {
		if consumer.EventType != event.Type {
			continue
		}
		if err := consumer.Handle(ctx, event); err != nil {
			return err
		}
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterPublish); err != nil {
		return err
	}
	_, err := w.uow.Exec(ctx, `UPDATE events SET published_at = now() WHERE id = $1`, event.ID)
	return err
}

func (w *world) poll(ctx context.Context) error {
	return errors.Join(
		w.relay(ctx),
		w.module.Pollers["funding.deposit_watch"].Run(ctx),
		w.module.Pollers["funding.treasury_reconcile"].Run(ctx),
		w.module.Pollers["funding.confirm"].Run(ctx),
	)
}

const isQuiet = `SELECT NOT EXISTS (SELECT FROM events WHERE published_at IS NULL) AND NOT EXISTS (
	SELECT FROM money_ops o WHERE status IN ('created', 'signing', 'submitted', 'detected') AND kind <> 'onramp'
	OR kind = 'bounce' AND status = 'failed' AND (SELECT count(*) FROM chain_txs WHERE op_id = o.id) < 3
) AND NOT EXISTS (SELECT FROM chain_txs WHERE status IN ('signed', 'sent'))`

func (w *world) settle() {
	w.t.Helper()
	for range 30 {
		must(w.t, w.poll(w.t.Context()))
		var isDone bool
		must(w.t, w.uow.QueryRow(w.t.Context(), isQuiet).Scan(&isDone))
		if isDone {
			w.check()
			return
		}
		w.chain.Advance(100)
		w.pass(31 * time.Second)
		w.lapseLeases()
	}
	w.t.Fatal("the money never came to rest")
}

func (w *world) lapseLeases() {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), `UPDATE money_ops SET lease_until = now() - interval '1 second'
		WHERE lease_until IS NOT NULL`)
	must(w.t, err)
}

func (w *world) check() {
	w.t.Helper()
	ledgertest.Check(w.t, w.uow)
	if book, chain := w.cash(w.ana)+w.held(w.ana), w.chain.Balance(w.ana.address, usdc); book != chain {
		w.t.Errorf("ana holds %d on chain and %d in the book", chain, book)
	}
	for _, mint := range []string{usdc, stock} {
		if book, chain := w.quarantined(mint), w.chain.Balance(w.pot.address, mint); book != chain {
			w.t.Errorf("the pot holds %d %s on chain and %d in the book", chain, mint, book)
		}
	}
}

func (w *world) balance(owner contract.Owner, account contract.Account, mint string) int64 {
	w.t.Helper()
	balance, err := w.book.Reader.Balance(w.t.Context(), w.uow, owner, account, mint)
	must(w.t, err)
	return balance.Big().Int64()
}

func (w *world) cash(p person) int64 { return w.balance(contract.User(p.id), contract.Wallet, usdc) }

func (w *world) held(p person) int64 { return w.balance(contract.User(p.id), contract.HeldCash, usdc) }

func (w *world) quarantined(mint string) int64 {
	return w.balance(contract.Cabal(w.pot.id), contract.Quarantine, mint)
}

func (w *world) ops(kind contract.OpKind) []string {
	w.t.Helper()
	var got []string
	must(w.t, w.uow.QueryRow(w.t.Context(), `SELECT coalesce(array_agg(
		rtrim(status || ' ' || coalesce(detail ->> 'failure', '')) ORDER BY created_at, id), '{}')
		FROM money_ops WHERE kind = $1`, kind).Scan(&got))
	return got
}

func (w *world) events() []string {
	w.t.Helper()
	var types []string
	must(w.t, w.uow.QueryRow(w.t.Context(),
		`SELECT coalesce(array_agg(type ORDER BY occurred_at, id), '{}') FROM events`).Scan(&types))
	return types
}

func (w *world) require(what string, got, want any) {
	w.t.Helper()
	if g, v := fmt.Sprint(got), fmt.Sprint(want); g != v {
		w.t.Fatalf("%s: got %s, want %s", what, g, v)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testOutcomes(t *testing.T, flow string, isCrash bool, produce map[string]func(w *world) string) {
	t.Helper()
	listed := slices.DeleteFunc(listedOutcomes(t, flow), func(outcome string) bool {
		return strings.HasPrefix(outcome, "crash:") != isCrash
	})
	if len(listed) != len(produce) {
		t.Errorf("flow %s lists %v, %d are tested", flow, listed, len(produce))
	}
	for _, outcome := range listed {
		t.Run(outcome, func(t *testing.T) {
			t.Parallel()
			run, isCovered := produce[outcome]
			if !isCovered {
				t.Fatalf("no test produces %s", outcome)
			}
			if got := run(newWorld(t)); got != outcome {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func listedOutcomes(t *testing.T, flow string) []string {
	t.Helper()
	flows, err := os.OpenRoot("../../../../../packages/flows/backend")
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

func (w *world) isPaused() (isPaused bool) {
	w.t.Helper()
	must(w.t, w.uow.QueryRow(w.t.Context(), `SELECT 'reconcile_deficit' = ANY(pause_reasons) FROM cabals WHERE id = $1`,
		w.pot.id).Scan(&isPaused))
	return isPaused
}
