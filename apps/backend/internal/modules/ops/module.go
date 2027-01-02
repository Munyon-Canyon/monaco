package ops

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/contract"
	opshttp "github.com/monaco/monaco/apps/backend/internal/modules/ops/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW          *db.UnitOfWork
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Users        identity.Users
	PostHog      app.PostHog
	Log          *slog.Logger
	Now          func() time.Time
}

type Consumer struct {
	Name   string
	Events []string
	Handle func(ctx context.Context, event events.Envelope) error
}

type Poller struct {
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Module struct {
	Routes         map[string]http.Handler
	Consumers      []Consumer
	Pollers        map[string]Poller
	GlobalPause    contract.GlobalPause
	SetMinIOSBuild func(ctx context.Context, order app.MinBuildOrder) error
	GrantAdmin     func(ctx context.Context, order app.AdminOrder) error
	RevokeAdmin    func(ctx context.Context, order app.AdminOrder) error
}

func New(d Deps) Module {
	a := app.App{UoW: d.UoW, Users: d.Users, PostHog: d.PostHog}
	api := opshttp.API{App: a, Authenticate: d.Authenticate, Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log}
	watch := &app.DeadLetterWatch{UoW: d.UoW, Log: d.Log}
	return Module{
		Routes: api.Routes(),
		Consumers: []Consumer{
			{Name: "admin.audit", Events: []string{events.AdminAction{}.EventType()}, Handle: a.AuditAdminAction},
			{Name: "analytics", Events: analyticsEvents(), Handle: a.ExportEvent},
		},
		Pollers:        map[string]Poller{"admin.deadletters": {Every: time.Minute, Run: watch.RecordDeadLetter}},
		GlobalPause:    app.GlobalPause{},
		SetMinIOSBuild: a.SetMinIOSBuild,
		GrantAdmin:     a.GrantAdmin,
		RevokeAdmin:    a.RevokeAdmin,
	}
}

func analyticsEvents() []string {
	return []string{
		"user.created",
		"cabal.created", "cabal.updated", "cabal.access_requested", "cabal.access_decided",
		"cabal.member_joined", "cabal.member_left",
		"wallet.balance_rose", "deposit.credited", "onramp.status_changed",
		"withdrawal.submitted", "withdrawal.confirmed", "withdrawal.failed",
		"cabal.fund_submitted", "cabal.funded", "cabal.fund_failed",
		"proposal.created", "proposal.passed", "proposal.failed", "proposal.expired",
		"proposal.executed", "proposal.execution_blocked", "vote.cast",
		"trade.blocked", "trade.submitted", "trade.confirmed", "trade.failed",
		"cashout.started", "cashout.completed", "cashout.partial", "cashout.failed",
		"follow.created", "follow.removed", "comment.created", "comment.deleted",
	}
}
