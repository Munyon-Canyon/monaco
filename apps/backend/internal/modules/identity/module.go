package identity

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	identityhttp "github.com/monaco/monaco/apps/backend/internal/modules/identity/http"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW      *db.UnitOfWork
	Privy    auth.Privy
	Balances treasury.Balances
	Photos   app.PhotoStore
	Log      *slog.Logger
	Now      func() time.Time
}

type Module struct {
	Routes  map[string]http.Handler
	Users   contract.Users
	Wallets contract.Wallets
	Devices contract.Devices
	Blocks  contract.Blocks

	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
}

func New(d Deps) Module {
	api := identityhttp.API{
		App: app.App{
			UoW: d.UoW, Privy: d.Privy, Balances: d.Balances, Photos: d.Photos, Uploads: app.NewUploadLimit(d.Now),
		},
		Idem: idem.NewStore(d.UoW, d.Now),
		Log:  d.Log,
	}
	return Module{
		Routes: api.Routes(), Users: app.Users{Photos: d.Photos},
		Wallets: app.Wallets{}, Devices: app.Devices{}, Blocks: app.Blocks{},
		Authenticate: api.App.Authenticate,
	}
}
