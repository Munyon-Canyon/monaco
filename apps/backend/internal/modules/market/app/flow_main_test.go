package app_test

import (
	"context"
	"log/slog"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko/coingeckotest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter/jupitertest"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type oneToken struct{}

func (oneToken) Tokens(context.Context) ([]app.Token, error) {
	return []app.Token{{
		Symbol: "AAPLx", Mint: "apple", Decimals: 8, DisplayName: "Apple", IsTradable: true,
		Multiplier: contract.Multiplier{Num: 1, Den: 1},
	}}, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow := t.Context(), db.New(testkit.DB(t))
	prices, history := jupitertest.NewPrices(), coingeckotest.NewHistory()
	now := time.Date(2027, 1, 4, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a := app.App{
		UoW:       uow,
		Jupiter:   prices,
		XStocks:   oneToken{},
		CoinGecko: history,
		Now:       clock,
		Log:       slog.New(slog.DiscardHandler),
	}

	must(t, a.SyncCatalog(ctx))
	_, err := uow.Exec(ctx, `UPDATE assets SET verified_at = now(), enabled = true`)
	must(t, err)
	history.Set("apple", coingecko.DailyPrice{At: now.AddDate(0, 0, -3), MicrosPerShare: 90})
	must(t, a.BackfillPrices(ctx, "AAPLx"))
	prices.Set("apple", 100)
	must(t, a.SamplePrices(ctx))
	now = now.Add(time.Minute)
	prices.Set("apple", 105)
	must(t, a.SamplePrices(ctx))

	apple, err := app.Assets{}.BySymbol(ctx, uow, "AAPLx")
	must(t, err)
	latest, err := app.Prices{}.Latest(ctx, uow, []uuid.UUID{apple.ID})
	must(t, err)
	if got := latest[apple.ID]; got.MicrosPerShare.Cmp(big.NewInt(105)) != 0 || !got.At.Equal(now) {
		t.Fatalf("the latest price is %+v", got)
	}
	chart, err := app.History{Now: clock}.Series(ctx, uow, contract.Subject{
		Kind: contract.AssetSubject, ID: apple.ID,
	}, contract.All)
	must(t, err)
	if len(chart) != 2 || chart[0].Micros.Cmp(big.NewInt(90)) != 0 {
		t.Fatalf("the chart is %+v", chart)
	}
	var ticks, moves int
	must(t, uow.QueryRow(ctx, `SELECT count(*) FILTER (WHERE type = 'price.tick'),
		count(*) FILTER (WHERE type = 'asset.price_moved' AND subject = $1) FROM events`,
		apple.ID.String()).Scan(&ticks, &moves))
	if ticks != 2 || moves != 1 {
		t.Fatalf("the outbox holds %d ticks and %d moves", ticks, moves)
	}
}
