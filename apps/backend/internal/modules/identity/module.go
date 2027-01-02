package identity

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/app"
	identityhttp "github.com/monaco/monaco/apps/backend/internal/modules/identity/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW      *db.UnitOfWork
	Privy    auth.Privy
	Balances app.Balances
	Photos   app.PhotoStore
	Log      *slog.Logger
	Now      func() time.Time
}

func Routes(d Deps) map[string]http.Handler {
	return identityhttp.API{
		App: app.App{
			UoW: d.UoW, Privy: d.Privy, Balances: d.Balances, Photos: d.Photos, Uploads: app.NewUploadLimit(d.Now),
		},
		Idem: idem.NewStore(d.UoW, d.Now),
		Log:  d.Log,
	}.Routes()
}
