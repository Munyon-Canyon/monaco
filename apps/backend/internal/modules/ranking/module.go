package ranking

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	rankinghttp "github.com/monaco/monaco/apps/backend/internal/modules/ranking/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Deps struct {
	UoW          *db.UnitOfWork
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Banned       app.BannedCabals
	Cabals       app.Cabals
	Members      app.Members
	People       app.People
	Blocks       app.Blocks
	Follows      app.Follows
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
			Banned:  d.Banned,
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
	Cabals    app.OpenCabals
	Pots      app.Pots
	Ledger    app.Ledger
	Assets    app.Assets
	Prices    market.Prices
	History   app.History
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
		UoW: d.UoW, Cabals: d.Cabals, Pots: d.Pots, Ledger: d.Ledger, Assets: d.Assets, Prices: d.Prices,
		History: d.History, Log: d.Log, Now: d.Now,
	}
	return Jobs{
		RunValuation: valuation.RunValuation,
		Hints:        app.Hints{Publisher: d.Publisher}.OnSnapshotWritten,
	}
}
