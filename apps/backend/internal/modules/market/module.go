package market

import (
	"context"
	"log/slog"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

type Deps struct {
	UoW       *db.UnitOfWork
	Jupiter   jupiter.PriceAPI
	XStocks   app.XStocks
	CoinGecko coingecko.HistoryAPI
	Now       func() time.Time
	Pause     func(ctx context.Context, d time.Duration) error
	Log       *slog.Logger
}

type Poller struct {
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Module struct {
	Pollers        map[string]Poller
	BackfillPrices func(ctx context.Context, symbol string) error
	Assets         contract.Assets
	Catalog        contract.Catalog
	Prices         contract.Prices
	History        contract.History
}

func New(d Deps) Module {
	a := app.App(d)
	return Module{
		Pollers: map[string]Poller{
			"market.prices":  {Every: time.Minute, Run: a.SamplePrices},
			"market.catalog": {Every: time.Hour, Run: a.SyncCatalog},
		},
		BackfillPrices: a.BackfillPrices,
		Assets:         app.Assets{}, Catalog: app.Assets{}, Prices: app.Prices{}, History: app.History{Now: d.Now},
	}
}
