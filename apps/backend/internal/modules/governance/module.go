package governance

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	governancehttp "github.com/monaco/monaco/apps/backend/internal/modules/governance/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	App          app.App
	Authenticate governancehttp.Authenticate
	Log          *slog.Logger
}

type Consumer struct {
	Events []string
	Handle func(ctx context.Context, tx *db.Tx, event events.Envelope) error
}

type Poller struct {
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Module struct {
	Routes    map[string]http.Handler
	Consumers map[string]Consumer
	Pollers   map[string]Poller
	Proposals contract.Proposals
}

func New(d Deps) Module {
	api := governancehttp.API{
		App: d.App, Authenticate: d.Authenticate, Idem: idem.NewStore(d.App.UoW, d.App.Now), Log: d.Log,
	}
	return Module{
		Routes: api.Routes(),
		Consumers: map[string]Consumer{
			"governance.ban_voids": {
				Events: []string{"user.account_status_changed"}, Handle: d.App.VoidProposalsOfBanned,
			},
			"governance.trade_outcome": {
				Events: []string{"trade.confirmed", "trade.blocked", "trade.failed", "trade.retry_requested"},
				Handle: d.App.RecordTradeOutcome,
			},
		},
		Pollers: map[string]Poller{
			"governance.proposal_expiry": {Every: 15 * time.Second, Run: d.App.ExpireProposals},
		},
		Proposals: app.Proposals{},
	}
}
