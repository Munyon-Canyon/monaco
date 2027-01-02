package market_test

import (
	"context"
	"encoding/csv"
	"log/slog"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/monaco/monaco/apps/backend/internal/modules/market"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko/coingeckotest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter/jupitertest"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const dollar = 1_000_000

type world struct {
	t       *testing.T
	uow     *db.UnitOfWork
	jupiter *jupitertest.Prices
	xstocks *xstocks
	gecko   *coingeckotest.History
	now     time.Time
	pauses  int
	module  market.Module
}

type xstocks struct {
	tokens []app.Token
	isDown bool
}

func (x *xstocks) Tokens(context.Context) ([]app.Token, error) {
	if x.isDown {
		return nil, errs.New(errs.Unavailable, "xstocks is down")
	}
	return x.tokens, nil
}

func token(symbol, mint string) app.Token {
	return app.Token{
		Symbol: symbol, Mint: mint, Decimals: 8, DisplayName: symbol + " stock", IsTradable: true,
		Multiplier: contract.Multiplier{Num: 1, Den: 1},
	}
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return newWorldOn(t, testkit.DB(t))
}

func newWorldOn(t *testing.T, pool *pgxpool.Pool) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(pool), jupiter: jupitertest.NewPrices(), gecko: coingeckotest.NewHistory(),
		xstocks: &xstocks{tokens: []app.Token{token("AAPLx", "apple"), token("TSLAx", "tesla")}},
		now:     time.Date(2027, 1, 4, 15, 0, 20, 0, time.UTC),
	}
	w.module = w.moduleAt(func() time.Time { return w.now })
	w.must(w.sync(t.Context()))
	w.exec(`UPDATE assets SET verified_at = now(), enabled = true`)
	w.jupiter.Set("apple", 100*dollar)
	w.jupiter.Set("tesla", 200*dollar)
	return w
}

func (w *world) moduleAt(now func() time.Time) market.Module {
	return market.New(market.Deps{
		UoW: w.uow, Jupiter: w.jupiter, XStocks: w.xstocks, CoinGecko: w.gecko, Now: now,
		Pause: func(context.Context, time.Duration) error { w.pauses++; return nil },
		Log:   slog.New(slog.DiscardHandler),
	})
}

func (w *world) sync(ctx context.Context) error { return w.module.Pollers["market.catalog"].Run(ctx) }

func (w *world) sample(ctx context.Context) error { return w.module.Pollers["market.prices"].Run(ctx) }

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) exec(sql string) {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), sql)
	w.must(err)
}

func (w *world) count(sql string) int {
	w.t.Helper()
	var n int
	w.must(w.uow.QueryRow(w.t.Context(), sql).Scan(&n))
	return n
}

func (w *world) requireCount(want int, sql string) {
	w.t.Helper()
	if got := w.count(sql); got != want {
		w.t.Fatalf("%s = %d, want %d", sql, got, want)
	}
}

func (w *world) sampleApple(dollars int64) {
	w.t.Helper()
	w.now = w.now.Add(time.Minute)
	w.jupiter.Set("apple", dollars*dollar)
	w.must(w.sample(w.t.Context()))
}

func (w *world) requireMoves(want ...string) {
	w.t.Helper()
	var got []string
	w.must(w.uow.QueryRow(w.t.Context(), `SELECT coalesce(array_agg(
		payload->>'trading_day' || ' ' || (payload->>'direction') || ' ' || (payload->>'change_bps')
		ORDER BY occurred_at), '{}') FROM events WHERE type = 'asset.price_moved'`).Scan(&got))
	if !slices.Equal(got, want) {
		w.t.Fatalf("moves %v, want %v", got, want)
	}
}

func (w *world) asset(symbol string) contract.Asset {
	w.t.Helper()
	asset, err := w.module.Assets.BySymbol(w.t.Context(), w.uow, symbol)
	w.must(err)
	return asset
}

func (w *world) latest(id uuid.UUID) contract.Price {
	w.t.Helper()
	prices, err := w.module.Prices.Latest(w.t.Context(), w.uow, []uuid.UUID{id})
	w.must(err)
	return prices[id]
}

func requireMicros(t *testing.T, got *big.Int, want int64) {
	t.Helper()
	if got == nil || got.Cmp(big.NewInt(want)) != 0 {
		t.Fatalf("got %v micros, want %d", got, want)
	}
}

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) error) {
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
			err := run(newWorld(t))
			if (err == nil) != (outcome == "ok") || err != nil && string(errs.CodeOf(err)) != outcome {
				t.Fatalf("ended with %v", err)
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
