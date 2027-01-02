package app_test

import (
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app/apptest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, bus, posthog := t.Context(), db.New(testkit.DB(t)), &apptest.Bus{}, &apptest.PostHog{}
	a := app.App{UoW: uow, Users: apptest.People{}, DeadLetters: bus, PostHog: posthog}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, err := apptest.People{}.SignUp(ctx, uow, "ana", false)
	must(err)
	must(a.GrantAdmin(ctx, app.AdminOrder{OperatorID: admin, Handle: "ana", Reason: "first admin"}))
	must(a.SetMinIOSBuild(ctx, app.MinBuildOrder{AdminID: admin, MinIOSBuild: 42, Reason: "old builds crash"}))
	redriven, err := bus.Kill(ctx, uow, "treasury.cashout", "timeout")
	must(err)
	must(a.RedriveDeadLetter(ctx, app.DeadLetterOrder{AdminID: admin, ID: redriven, Reason: "fixed"}))
	discarded, err := bus.Kill(ctx, uow, "notify", "timeout")
	must(err)
	must(a.DiscardDeadLetter(ctx, app.DeadLetterOrder{AdminID: admin, ID: discarded, Reason: "too old"}))

	rows, err := uow.Query(ctx, `SELECT id, type, version, subject, payload, actor_kind, actor_id, occurred_at
		FROM events WHERE type = 'admin.action' ORDER BY occurred_at`)
	must(err)
	var actions []events.Envelope
	for rows.Next() {
		var e events.Envelope
		must(rows.Scan(&e.ID, &e.Type, &e.Version, &e.Subject, &e.Payload, &e.Actor.Kind, &e.Actor.ID, &e.OccurredAt))
		actions = append(actions, e)
	}
	must(rows.Err())
	for _, action := range actions {
		must(a.AuditAdminAction(ctx, action))
		must(a.ExportEvent(ctx, action))
	}
	var trail string
	must(uow.QueryRow(ctx, `SELECT string_agg(action || ' ' || reason, ', ' ORDER BY created_at)
		FROM admin_actions WHERE actor_id = $1`, admin).Scan(&trail))
	want := "admin_grant first admin, app_config_set old builds crash, dead_letter_redrive fixed, " +
		"dead_letter_discard too old"
	if trail != want || len(posthog.Captures) != 4 {
		t.Fatalf("audit holds %q and PostHog %d events", trail, len(posthog.Captures))
	}
	if config, err := a.GetConfig(ctx); err != nil || config.MinIOSBuild != 42 {
		t.Fatalf("config is %+v, %v", config, err)
	}
}
