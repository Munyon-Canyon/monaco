package treasury

import (
	"context"
	"net/http"
	"time"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	treasuryhttp "github.com/monaco/monaco/apps/backend/internal/modules/treasury/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	app.App
	Authenticate treasuryhttp.Authenticate
}

type Consumer struct {
	Name   string
	Events []string
	Handle func(ctx context.Context, event events.Envelope) error
}

type Module struct {
	Routes    map[string]http.Handler
	Consumers []Consumer
	Pollers   map[string]func(ctx context.Context) error
	Pots      contract.Pots
	Ops       app.App
}

func NewBalances(locks ledger.Locks, reader ledger.BalanceReader, usdc string) contract.Balances {
	return app.Balances{Locks: locks, Reader: reader, USDC: usdc}
}

func NewPots(
	store ledger.Store, reader ledger.Reader, catalog market.Catalog, prices market.Prices, usdc string,
	now func() time.Time,
) contract.Pots {
	return app.App{Store: store, Reader: reader, Catalog: catalog, Prices: prices, USDC: usdc, Now: now}
}

func New(d Deps) Module {
	api := treasuryhttp.API{App: d.App, Authenticate: d.Authenticate, Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log}
	ended := []string{"trade.confirmed", "trade.failed"}
	return Module{
		Routes: api.Routes(),
		Consumers: []Consumer{
			{Name: "treasury.cashout", Events: ended, Handle: d.OnSaleEnded},
			{Name: "treasury.trades", Events: ended, Handle: d.OnTradeEnded},
			{Name: "treasury.cashout_payout", Events: []string{"cashout.started"}, Handle: d.OnCashOutStarted},
			{Name: "treasury.winddown", Events: []string{"cabal.banned"}, Handle: d.OnCabalBanned},
		},
		Pollers: map[string]func(ctx context.Context) error{
			"treasury.fund_confirm":   d.ConfirmFunds,
			"treasury.fund_settle":    d.SettleFunds,
			"treasury.refund_confirm": d.ConfirmRefunds,
			"treasury.cashout_sweep":  d.SweepCashOuts,
			"treasury.winddown_sweep": d.SweepWindDowns,
		},
		Pots: d.App,
		Ops:  d.App,
	}
}
