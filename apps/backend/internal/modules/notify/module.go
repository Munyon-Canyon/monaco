package notify

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/contract"
	notifyhttp "github.com/monaco/monaco/apps/backend/internal/modules/notify/http"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/idem"
)

type Deps struct {
	UoW          *db.UnitOfWork
	Authenticate func(ctx context.Context, token string) (uuid.UUID, error)
	Users        identity.Users
	Devices      identity.Devices
	APNS         apns.Client
	Log          *slog.Logger
	Now          func() time.Time
}

type Consumer struct {
	Name      string
	EventType string
	Handle    func(ctx context.Context, event events.Envelope) error
}

type Module struct {
	Routes       map[string]http.Handler
	Consumers    []Consumer
	SendTestPush func(ctx context.Context, userID uuid.UUID, kind string) error
}

func New(d Deps) Module {
	a := app.App{
		UoW: d.UoW, Users: d.Users, Devices: d.Devices, APNS: d.APNS, Changes: app.NewChangeLimit(d.Now),
	}
	api := notifyhttp.API{App: a, Authenticate: d.Authenticate, Idem: idem.NewStore(d.UoW, d.Now), Log: d.Log}
	return Module{
		Routes: api.Routes(),
		Consumers: []Consumer{
			{Name: "notify", EventType: contract.TestRequested{}.EventType(), Handle: a.Notify},
			{
				Name:      "notify.disable_devices_user_deleted",
				EventType: identity.UserDeleted{}.EventType(),
				Handle:    a.DisableDevices,
			},
		},
		SendTestPush: a.SendTestPush,
	}
}
