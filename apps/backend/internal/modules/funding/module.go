package funding

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	fundinghttp "github.com/monaco/monaco/apps/backend/internal/modules/funding/http"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW           *db.UnitOfWork
	Authenticate  func(ctx context.Context, token string) (uuid.UUID, error)
	Ledger        ledger.Store
	Reader        ledger.Reader
	Cycle         ledger.Cycle
	Wallets       identity.Wallets
	Chain         app.Chain
	Signer        app.Signer
	Assets        market.Assets
	Prices        market.Prices
	Pauses        cabal.Lifecycle
	USDC          string
	WebhookSecret string
	Log           *slog.Logger
	Now           func() time.Time
	Wait          func(ctx context.Context, d time.Duration) error
}

type Consumer struct {
	Name      string
	EventType string
	Handle    func(ctx context.Context, event events.Envelope) error
}

type Poller struct {
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Module struct {
	Routes    map[string]http.Handler
	Consumers []Consumer
	Pollers   map[string]Poller
	TopUps    contract.TopUps
}

func New(d Deps) Module {
	a := app.App{
		UoW:     d.UoW,
		Ledger:  d.Ledger,
		Reader:  d.Reader,
		Cycle:   d.Cycle,
		Wallets: d.Wallets,
		Chain:   d.Chain,
		Signer:  d.Signer,
		Assets:  d.Assets,
		Prices:  d.Prices,
		Pauses:  d.Pauses,
		USDC:    d.USDC,
		Log:     d.Log,
		Now:     d.Now,
		Wait:    d.Wait,
		Memory:  app.NewMemory(),
	}
	api := fundinghttp.API{
		App: a, Authenticate: d.Authenticate, WebhookSecret: d.WebhookSecret,
		Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log,
	}
	balanceRose := contract.WalletBalanceRose{}.EventType()
	return Module{
		Routes: api.Routes(),
		Consumers: []Consumer{
			{
				Name: "funding.credit_deposit", EventType: balanceRose,
				Handle: a.OnBalanceRose(identity.UserOwner, a.CreditDeposit),
			},
			{
				Name: "funding.detect_external_deposit", EventType: balanceRose,
				Handle: a.OnBalanceRose(identity.CabalOwner, a.DetectExternalDeposit),
			},
			{
				Name: "funding.bounce", EventType: contract.ExternalDepositDetected{}.EventType(),
				Handle: a.Bounce,
			},
		},
		Pollers: map[string]Poller{
			"funding.deposit_watch":      {Every: time.Minute, Run: a.WatchDeposits},
			"funding.treasury_reconcile": {Every: 5 * time.Minute, Run: a.ReconcileTreasury},
			"funding.confirm":            {Every: 5 * time.Second, Run: a.ConfirmTransfers},
		},
		TopUps: a,
	}
}
