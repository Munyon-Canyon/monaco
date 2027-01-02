package trading

import (
	"context"
	"net/http"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	tradinghttp "github.com/monaco/monaco/apps/backend/internal/modules/trading/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Consumer struct {
	Event  string
	Handle func(ctx context.Context, tx *db.Tx, event events.Event) error
}

type Module struct {
	Routes       map[string]http.Handler
	Consumers    map[string]Consumer
	Pollers      map[string]func(ctx context.Context) error
	ForceResolve func(ctx context.Context, order app.ForceResolve) error
	Swaps        contract.Swaps
	Quotes       contract.Quotes
}

func New(a app.App, sessions identity.Sessions) Module {
	api := tradinghttp.API{App: a, Sessions: sessions, Idem: idem.NewStore(a.UoW, a.Now), Log: a.Log}
	return Module{
		Routes: api.Routes(),
		Consumers: map[string]Consumer{
			"trading.engine":       {Event: app.ProposalPassed{}.EventType(), Handle: a.ExecuteTrade},
			"trading.cashout_sell": {Event: app.CashOutStarted{}.EventType(), Handle: a.SellCashOut},
		},
		Pollers: map[string]func(ctx context.Context) error{
			"trading.swap_confirm":       a.ConfirmSwaps,
			"trading.swap_sweep":         a.SweepWaiting,
			"trading.cashout_sell_sweep": a.SweepCashOutSells,
		},
		ForceResolve: a.ForceResolveSwap,
		Swaps:        a,
		Quotes:       a,
	}
}
