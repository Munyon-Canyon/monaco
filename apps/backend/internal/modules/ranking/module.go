package ranking

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	rankinghttp "github.com/monaco/monaco/apps/backend/internal/modules/ranking/http"
	social "github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Deps struct {
	UoW          *db.UnitOfWork
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Census       cabal.Census
	Cabals       cabal.Cabals
	Members      cabal.Members
	People       identity.Users
	Blocks       identity.Blocks
	Follows      social.Follows
	Log          *slog.Logger
}

type Module struct {
	Routes map[string]http.Handler
	Values contract.Values
}

func New(d Deps) Module {
	api := rankinghttp.API{
		Boards: app.Boards{
			UoW:     d.UoW,
			Census:  d.Census,
			Cabals:  d.Cabals,
			Members: d.Members,
			People:  d.People,
			Blocks:  d.Blocks,
			Follows: d.Follows,
		},
		Authenticate: d.Authenticate,
		Log:          d.Log,
	}
	return Module{Routes: api.Routes(), Values: app.Values{}}
}

type JobDeps struct {
	UoW       *db.UnitOfWork
	Cabals    cabal.Census
	Pots      treasury.Pots
	Ledger    ledger.BalanceReader
	Catalog   market.Catalog
	Prices    market.Prices
	History   market.History
	USDC      string
	Publisher app.Publisher
	Log       *slog.Logger
	Now       func() time.Time
}

type Jobs struct {
	RunValuation func(ctx context.Context) error
	Hints        func(ctx context.Context, envelope events.Envelope) error
}

func NewJobs(d JobDeps) Jobs {
	valuation := app.Valuation{
		UoW: d.UoW, Cabals: d.Cabals, Pots: d.Pots, Ledger: d.Ledger, Catalog: d.Catalog, Prices: d.Prices,
		History: d.History, USDC: d.USDC, Log: d.Log, Now: d.Now,
	}
	return Jobs{
		RunValuation: valuation.RunValuation,
		Hints:        app.Hints{Publisher: d.Publisher}.OnSnapshotWritten,
	}
}
