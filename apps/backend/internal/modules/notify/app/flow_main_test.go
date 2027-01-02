package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/notify/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/apns/apnstest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type people struct {
	identity.Users
	off []identity.PushKind
}

func (*people) Standing(context.Context, db.Querier, uuid.UUID) (identity.Standing, error) {
	return identity.Active, nil
}

func (p *people) PushOff(
	_ context.Context, _ db.Querier, ids []uuid.UUID,
) (map[uuid.UUID][]identity.PushKind, error) {
	return map[uuid.UUID][]identity.PushKind{ids[0]: p.off}, nil
}

func (p *people) SetPushOff(_ context.Context, _ *db.Tx, _ uuid.UUID, off []identity.PushKind) error {
	p.off = off
	return nil
}

type phones struct {
	identity.Devices
	registered []identity.Device
}

func (p *phones) Register(_ context.Context, _ *db.Tx, device identity.Device) error {
	p.registered = append(p.registered, device)
	return nil
}

func (p *phones) TokensOf(context.Context, db.Querier, []uuid.UUID) ([]identity.Device, error) {
	return p.registered, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, apple := t.Context(), db.New(testkit.DB(t)), apnstest.NewApple()
	a := app.App{
		UoW: uow, Users: &people{}, Devices: &phones{}, APNS: apple,
		Changes: app.NewChangeLimit(func() time.Time { return time.Unix(0, 0) }),
	}
	var ana uuid.UUID
	must(t, uow.QueryRow(ctx, `INSERT INTO users (privy_user_id) VALUES ('ana') RETURNING id`).Scan(&ana))
	must(t, a.RegisterDevice(ctx, ana, "phone", "sandbox"))
	switches, err := a.NotificationPreferences(ctx, ana)
	must(t, err)
	switches[domain.Money] = false
	must(t, a.SetNotificationPreferences(ctx, ana, switches))

	for _, kind := range []domain.Kind{domain.Money, domain.Replies} {
		must(t, a.SendTestPush(ctx, ana, string(kind)))
		var event events.Envelope
		must(t, uow.QueryRow(ctx, `SELECT id, type, version, payload FROM events
			WHERE type = 'notify.test_requested' AND payload ->> 'kind' = $1`, string(kind)).
			Scan(&event.ID, &event.Type, &event.Version, &event.Payload))
		must(t, a.Notify(ctx, event))
	}
	shown := apple.Shown("phone")
	if len(shown) != 1 || string(shown[0].Data) != `{"kind": "replies"}` {
		t.Fatalf("the phone shows %+v, want only the replies push", shown)
	}
	var sent int
	must(t, uow.QueryRow(ctx, `SELECT count(*) FROM events WHERE type = 'notification.sent'
		AND subject = $1::text AND payload ->> 'user_id' = $1`, ana.String()).Scan(&sent))
	if sent != 1 {
		t.Fatalf("%d notification.sent events about the person, want 1", sent)
	}
}
