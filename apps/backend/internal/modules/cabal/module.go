package cabal

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	cabalhttp "github.com/monaco/monaco/apps/backend/internal/modules/cabal/http"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW         *db.UnitOfWork
	Sessions    identity.Sessions
	People      identity.People
	Admins      identity.Admins
	Blocks      identity.Blocks
	Wallets     identity.Wallets
	PotWallets  app.PotWallets
	Treasury    app.Treasury
	Pictures    app.PictureStore
	GlobalPause app.GlobalPause
	Log         *slog.Logger
	Now         func() time.Time
}

type Module struct {
	Routes    map[string]http.Handler
	Consumers map[string]func(ctx context.Context, tx *db.Tx, event events.Event) error
	Pollers   map[string]func(ctx context.Context) error
	Cabals    contract.Cabals
	Lifecycle contract.Lifecycle
	Members   contract.Members
}

func New(d Deps) Module {
	a := app.App{
		UoW: d.UoW, People: d.People, Admins: d.Admins, Blocks: d.Blocks, Wallets: d.Wallets,
		PotWallets: d.PotWallets, Treasury: d.Treasury, Pictures: d.Pictures, GlobalPause: d.GlobalPause,
		Guesses: app.NewGuessLimit(d.Now),
	}
	api := cabalhttp.API{App: a, Sessions: d.Sessions, Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log}
	return Module{
		Routes: api.Routes(),
		Consumers: map[string]func(ctx context.Context, tx *db.Tx, event events.Event) error{
			"cabal.standing.deleted": a.OnUserDeleted,
			"cabal.standing.status":  a.OnUserStatusChanged,
		},
		Pollers: map[string]func(ctx context.Context) error{"cabal.invite_expiry": a.ExpireInvites},
		Cabals:  a.Reader(), Lifecycle: app.Lifecycle{}, Members: app.Members{},
	}
}
