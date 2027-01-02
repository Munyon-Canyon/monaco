package ops_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestARepeatedRedriveRequestRunsOnceAndRecordsWhatFailed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id, key := w.kill(), w.newID().String()
	for range 2 {
		got := w.orderWithKey(t.Context(), "admin", "redrive", id.String(), " fixed ", key)
		if got.Status != http.StatusNoContent {
			t.Fatalf("replied %d %s", got.Status, got.Code)
		}
	}
	w.requireStatus(id, "gone")
	actions := w.actions()
	if len(actions) != 1 || actions[0].Action != "dead_letter_redrive" || actions[0].TargetID != id.String() ||
		actions[0].Reason != "fixed" || !strings.Contains(string(actions[0].Before), "the pot is short") {
		t.Fatalf("recorded %+v", actions)
	}
}

func TestOfManyOperatorsClosingOneDeadLetterExactlyOneWins(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.kill()
	replies := make([]reply, 8)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() { replies[i] = w.order("admin", []string{"redrive", "discard"}[i%2], id.String(), "fixed") })
	}
	wg.Wait()
	won := 0
	for _, got := range replies {
		if got.Status == http.StatusNoContent {
			won++
		}
	}
	if actions := w.actions(); won != 1 || len(actions) != 1 {
		t.Fatalf("%d orders won and %d actions are recorded", won, len(actions))
	}
}

func TestARedriveTheBusRefusesLeavesTheLetterDeadAndNoAudit(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.kill()
	w.bus.IsDown = true
	if got := w.order("admin", "redrive", id.String(), "fixed"); got.Status != http.StatusServiceUnavailable {
		t.Fatalf("replied %d %s", got.Status, got.Code)
	}
	w.requireStatus(id, "dead")
	if actions := w.actions(); len(actions) != 0 {
		t.Fatalf("recorded %+v", actions)
	}
}

func TestThePollerReportsEachDeathOnceAndASecondDeathAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	poll := w.module.Pollers["admin.deadletters"].Run
	requireReports := func(want int) {
		t.Helper()
		w.must(poll(t.Context()))
		if got := strings.Count(w.logs.String(), `"msg":"dead letter"`); got != want {
			t.Fatalf("%d deaths reported, want %d: %s", got, want, w.logs)
		}
	}
	requireReports(0)
	id := w.kill()
	requireReports(1)
	requireReports(1)
	if log := w.logs.String(); !strings.Contains(log, `"consumer":"treasury.cashout"`) ||
		!strings.Contains(log, id.EventID.String()) || !strings.Contains(log, "the pot is short") {
		t.Fatalf("the report misses a field: %s", log)
	}
	_, err := w.uow.Exec(t.Context(), `UPDATE event_deliveries SET dead_at = dead_at + interval '1 minute'`)
	w.must(err)
	requireReports(2)
}

func TestAReplayedAdminActionWritesOneAuditRow(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	event, err := events.New("42", events.ByAdmin(w.people["admin"]), events.AdminAction{
		Action: "user_ban", TargetType: "user", TargetID: "42", Reason: "spam",
	})
	w.must(err)
	envelope := events.Envelope{Event: event, ID: w.newID(), OccurredAt: time.Unix(1_800_000_000, 0)}
	for range 2 {
		w.must(w.consumer("admin.audit").Handle(t.Context(), envelope))
	}
	var rows int
	var isSame bool
	w.must(w.uow.QueryRow(t.Context(), `SELECT count(*), bool_and(event_id = $1 AND actor_id = $2 AND created_at = $3
		AND action = 'user_ban' AND target_type = 'user' AND target_id = '42' AND reason = 'spam' AND before IS NULL)
		FROM admin_actions`, envelope.ID, w.people["admin"], envelope.OccurredAt).Scan(&rows, &isSame))
	if rows != 1 || !isSame {
		t.Fatalf("%d audit rows, as sent: %v", rows, isSame)
	}
}

func TestAnalyticsSendsIDsAndKindsAndNeverNamesAddressesOrAmounts(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, cabal := w.newID().String(), w.newID().String()
	payload, err := json.Marshal(map[string]any{
		"user_id": ana, "cabal_id": cabal, "kind": "invite", "failure": "SlippageExceeded",
		"handle": "ana", "display_name": "Ana", "amount": "5", "signature": "sig", "slice": map[string]string{"a": "1"},
		"address": "9xQeWvG816bUx9EPjHmaT23yvVM2ZWbrrpZb9PusVFin", "proposal_id": "ana@example.com",
		"to": "9xQeWvG816bUx9EPjHmaT23yvVM2ZWbrrpZb9PusVFin", "quoted_at": "Ana", "asset_id": nil,
	})
	w.must(err)
	envelope := events.Envelope{
		ID: w.newID(), OccurredAt: time.Unix(1_800_000_000, 0),
		Event: events.Event{Type: "cabal.fund_failed", Version: 9, Actor: events.BySystem(), Payload: payload},
	}
	w.must(w.consumer("analytics").Handle(t.Context(), envelope))
	got := w.posthog.Captures[0]
	if got.ID != envelope.ID || got.Event != "cabal.fund_failed" || got.DistinctID != ana ||
		got.At != envelope.OccurredAt {
		t.Errorf("sent %+v", got)
	}
	want := map[string]string{"user_id": ana, "cabal_id": cabal, "kind": "invite", "failure": "SlippageExceeded"}
	if len(got.Properties) != len(want) {
		t.Errorf("sent %v, want %v", got.Properties, want)
	}
	for key, value := range want {
		if got.Properties[key] != value {
			t.Errorf("%s is %q, want %q", key, got.Properties[key], value)
		}
	}
	w.posthog.IsDown = true
	if err := w.consumer("analytics").Handle(t.Context(), envelope); !errs.IsRetryable(err) {
		t.Errorf("an event PostHog did not take is not retried: %v", err)
	}
}

func TestAnalyticsSubscribesToExactlyTheEventsTheFlowsRouteToIt(t *testing.T) {
	t.Parallel()
	files, err := os.ReadDir("../../../../../packages/flows/backend")
	if err != nil {
		t.Fatal(err)
	}
	var routed []string
	for _, file := range files {
		flow := strings.TrimSuffix(file.Name(), ".tsv")
		if slices.Contains(flowCell(t, flow, "consumers"), "analytics") {
			routed = append(routed, flowCell(t, flow, "events")...)
		}
	}
	slices.Sort(routed)
	routed = slices.Compact(routed)
	got := slices.Sorted(slices.Values(newWorld(t).consumer("analytics").Events))
	if !slices.Equal(got, routed) {
		t.Fatalf("subscribed to %v, the flows route %v", got, routed)
	}
}

func TestOnlyAnAdminSetsTheMinimumBuildAndEachChangeIsRecordedOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	set := func(who string, build int64, reason string) errs.Code {
		err := w.module.SetMinIOSBuild(t.Context(), app.MinBuildOrder{
			AdminID: w.people[who], MinIOSBuild: build, Reason: reason,
		})
		if err == nil {
			return "ok"
		}
		return errs.CodeOf(err)
	}
	for _, step := range []struct {
		who    string
		build  int64
		reason string
		want   errs.Code
	}{
		{"ana", 7, "old", identity.AdminForbidden},
		{"admin", 7, "", identity.ReasonRequired},
		{"admin", -1, "old", errs.InvalidInput},
		{"admin", 7, "old", "ok"},
		{"admin", 7, "old", "ok"},
		{"admin", 9, "older", "ok"},
	} {
		if got := set(step.who, step.build, step.reason); got != step.want {
			t.Errorf("%+v ended in %s", step, got)
		}
	}
	got := w.send(t.Context(), "", "GET /v1/app/config", "", "")
	if got.MinIOSBuild == nil || *got.MinIOSBuild != 9 {
		t.Errorf("the app reads %v", got.MinIOSBuild)
	}
	actions := w.actions()
	if len(actions) != 2 || !strings.Contains(string(actions[0].Before), "0") ||
		!strings.Contains(string(actions[1].Before), "7") ||
		!strings.Contains(string(actions[1].After), "9") {
		t.Errorf("recorded %+v", actions)
	}
}

func TestOnlyAnAdminChangesAdminRightsOnceOneExists(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	order := func(who, handle, reason string) app.AdminOrder {
		return app.AdminOrder{OperatorID: w.people[who], Handle: handle, Reason: reason}
	}
	if err := w.module.RevokeAdmin(
		t.Context(),
		order("ana", "admin", "mine now"),
	); errs.CodeOf(
		err,
	) != identity.AdminForbidden {
		t.Errorf("a member revoked an admin: %v", err)
	}
	if err := w.module.GrantAdmin(t.Context(), order("admin", "ana", "")); errs.CodeOf(err) != identity.ReasonRequired {
		t.Errorf("a grant without a reason: %v", err)
	}
	if err := w.module.GrantAdmin(
		t.Context(),
		order("admin", "nobody", "help"),
	); errs.CodeOf(
		err,
	) != identity.UserNotFound {
		t.Errorf("a grant to nobody: %v", err)
	}
	if err := w.module.GrantAdmin(
		t.Context(),
		order("ana", "ana", "me too"),
	); errs.CodeOf(
		err,
	) != identity.AdminForbidden {
		t.Errorf("a member made themself admin: %v", err)
	}
	w.must(w.module.GrantAdmin(t.Context(), order("admin", "ana", "second operator")))
	w.must(w.module.GrantAdmin(t.Context(), order("admin", "ana", "again")))
	w.must(w.module.RevokeAdmin(t.Context(), order("ana", "admin", "left")))
	var admins []string
	w.must(w.uow.QueryRow(t.Context(), `SELECT array_agg(handle) FROM users WHERE is_admin`).Scan(&admins))
	if actions := w.actions(); !slices.Equal(admins, []string{"ana"}) || len(actions) != 2 {
		t.Fatalf("admins are %v after %+v", admins, actions)
	}
}

func TestOfManyOperatorsPausingEverythingOneChangesItAndResumeLiftsItOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	set := func(isOn bool) (isChanged bool) {
		if err := w.uow.Do(t.Context(), func(tx *db.Tx) (err error) {
			isChanged, err = w.module.GlobalPause.Set(t.Context(), tx, isOn, w.people["admin"])
			return err
		}); err != nil {
			t.Error(err)
		}
		return isChanged
	}
	requireOn := func(want bool) {
		t.Helper()
		if isOn, err := w.module.GlobalPause.IsOn(t.Context(), w.uow); err != nil || isOn != want {
			t.Fatalf("paused is %v, %v, want %v", isOn, err, want)
		}
	}
	requireOn(false)
	changed := make([]bool, 8)
	var wg sync.WaitGroup
	for i := range changed {
		wg.Go(func() { changed[i] = set(true) })
	}
	wg.Wait()
	if won := len(slices.DeleteFunc(changed, func(isChanged bool) bool { return !isChanged })); won != 1 {
		t.Fatalf("%d pauses each claim to be the first", won)
	}
	requireOn(true)
	if !set(false) || set(false) {
		t.Fatal("the resume did not lift the pause exactly once")
	}
	requireOn(false)
}

func TestRacingOperatorsLeaveAnAuditTrailThatMatchesWhatHappened(t *testing.T) {
	t.Parallel()
	w := newWorldOn(t, testkit.FreshDB(t))
	_, err := w.uow.Exec(t.Context(), `CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS
			'BEGIN PERFORM pg_sleep(0.1); RETURN NEW; END';
		CREATE TRIGGER slow BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION slow();
		CREATE TRIGGER slow BEFORE INSERT ON ops_settings FOR EACH ROW EXECUTE FUNCTION slow()`)
	w.must(err)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			if err := w.module.GrantAdmin(t.Context(), app.AdminOrder{
				OperatorID: w.people["admin"], Handle: "ana", Reason: "help",
			}); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if err := w.module.SetMinIOSBuild(t.Context(), app.MinBuildOrder{
				AdminID: w.people["admin"], MinIOSBuild: int64(i + 1), Reason: "old",
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	grants, lastBuild := 0, `{"min_ios_build": 0}`
	actions := w.actions()
	for _, action := range actions {
		if action.Action == "admin_grant" {
			grants++
			continue
		}
		if string(action.Before) != lastBuild {
			t.Errorf("a change from %s is recorded as from %s", lastBuild, action.Before)
		}
		lastBuild = string(action.After)
	}
	if grants != 1 || len(actions) != 3 {
		t.Errorf("%d grants among %+v", grants, actions)
	}
}
