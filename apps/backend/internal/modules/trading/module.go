package trading

import (
	"context"
	"net/http"
	"time"

	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	tradinghttp "github.com/monaco/monaco/apps/backend/internal/modules/trading/http"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Consumer struct {
	Name      string
	EventType string
	Handle    func(ctx context.Context, tx *db.Tx, event events.Event) error
}

type Poller struct {
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Module struct {
	Routes       map[string]http.Handler
	Consumers    []Consumer
	Pollers      map[string]Poller
	ForceResolve func(ctx context.Context, order app.ForceResolve) error
	Swaps        contract.Swaps
	Trades       contract.Trades
	Quotes       contract.Quotes
}

func New(a app.App, authenticate tradinghttp.Authenticate) Module {
	api := tradinghttp.API{App: a, Authenticate: authenticate, Idem: idem.NewStore(a.UoW, a.Now), Log: a.Log}
	return Module{
		Routes: api.Routes(),
		Consumers: []Consumer{
			{Name: "trading.engine", EventType: governance.ProposalPassed{}.EventType(), Handle: a.ExecuteTrade},
			{Name: "trading.cashout_sell", EventType: treasury.CashOutStarted{}.EventType(), Handle: a.SellCashOut},
		},
		Pollers: map[string]Poller{
			"trading.swap_confirm":       {Every: 2 * time.Second, Run: a.ConfirmSwaps},
			"trading.swap_sweep":         {Every: 5 * time.Second, Run: a.SweepWaiting},
			"trading.cashout_sell_sweep": {Every: 15 * time.Second, Run: a.SweepCashOutSells},
		},
		ForceResolve: a.ForceResolveSwap,
		Swaps:        a,
		Trades:       a,
		Quotes:       a,
	}
}
