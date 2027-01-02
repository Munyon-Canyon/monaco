package social

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	socialhttp "github.com/monaco/monaco/apps/backend/internal/modules/social/http"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW          *db.UnitOfWork
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Users        identity.Users
	Blocks       identity.Blocks
	Cabals       cabal.Cabals
	Members      cabal.Members
	Proposals    governance.Proposals
	Trades       trading.Trades
	Catalog      market.Catalog
	Realtime     app.Realtime
	Reports      app.ReportGauge
	Log          *slog.Logger
	Now          func() time.Time
}

type Module struct {
	Routes    map[string]http.Handler
	Consumers []app.Consumer
	Follows   contract.Follows
}

func New(d Deps) Module {
	social := app.App{
		UoW: d.UoW, Users: d.Users, Blocks: d.Blocks, Cabals: d.Cabals, Members: d.Members,
		Proposals: d.Proposals, Trades: d.Trades, Catalog: d.Catalog, Realtime: d.Realtime, Reports: d.Reports,
		Limits: app.NewLimits(d.Now), Log: d.Log,
	}
	api := socialhttp.API{App: social, Authenticate: d.Authenticate, Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log}
	return Module{Routes: api.Routes(), Consumers: social.Consumers(), Follows: app.Follows{}}
}
