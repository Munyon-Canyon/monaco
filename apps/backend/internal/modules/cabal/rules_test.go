package cabal_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (w *world) deliver(consumer string, payload events.Payload) {
	w.t.Helper()
	event, err := events.New("user", events.BySystem(), payload)
	if err != nil {
		w.t.Fatal(err)
	}
	for range 2 {
		w.do(func(tx *db.Tx) error { return w.module.Consumers[consumer](w.t.Context(), tx, event) })
	}
}

func (w *world) do(fn func(tx *db.Tx) error) {
	w.t.Helper()
	if err := w.uow.Do(w.t.Context(), fn); err != nil {
		w.t.Fatal(err)
	}
}

func TestACreateRepeatedAfterItsStoredReplyIsGoneMakesNoSecondCabal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	w.signUp("ben")
	key := w.newKey()
	first := w.send(t.Context(), "ana", "POST /v1/cabals", createBody("open"), key)
	w.exec(`DELETE FROM idempotency_keys`)
	again := w.send(t.Context(), "ana", "POST /v1/cabals", createBody("open"), key)
	other := w.send(t.Context(), "ben", "POST /v1/cabals", createBody("open"), key)
	if first.ID == uuid.Nil || again.ID != first.ID || other.ID == first.ID || other.ID == uuid.Nil {
		t.Fatalf("one key made %v, then %v, and for another person %v", first.ID, again.ID, other.ID)
	}
	w.requireEvents("cabal.created", "cabal.created")
}

func TestOnlyOneOfParallelJoinsAddsTheMember(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.signUp("ben")
	codes := make([]string, 6)
	keys := make([]string, len(codes))
	for i := range keys {
		keys[i] = w.newKey()
	}
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = w.send(t.Context(), "ben", "POST /v1/join-codes/"+made.JoinCode+"/join", "", keys[i]).Code
		})
	}
	wg.Wait()
	slices.Sort(codes)
	if want := []string{"", "AlreadyMember"}; !slices.Equal(slices.Compact(codes), want) {
		t.Fatalf("replies were %q", codes)
	}
	w.requireEvents("cabal.created", "cabal.member_joined")
}

func TestTwoMembersLeavingAtOnceNeverLeaveTheCabalWithoutACreator(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.join("ben", made)
	w.join("cat", made)
	keys := map[string]string{"ana": w.newKey(), "ben": w.newKey()}
	var wg sync.WaitGroup
	for who, key := range keys {
		wg.Go(func() {
			if got := w.send(t.Context(), who, leaveRoute(made), "", key); got.Code != "" {
				t.Errorf("%s got %s", who, got.Code)
			}
		})
	}
	wg.Wait()
	w.requireMembers(made, "ana member removed, ben member removed, cat creator active")
}

func TestTheCreatorRoleSkipsABannedMemberAndFollowsAName(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	ben, cat, dan := w.join("ben", made), w.join("cat", made), w.join("dan", made)
	w.people.SetStanding(ben, identity.Banned)
	if got := w.call("ana", leaveRoute(made), `{"successor_id":"`+ben.String()+`"}`); got.Code != "InvalidInput" {
		t.Fatalf("a banned successor got %q", got.Code)
	}
	w.ok("ana", leaveRoute(made), `{"successor_id":"`+dan.String()+`"}`)
	w.ok("dan", leaveRoute(made), "")
	w.requireMembers(made, "ana member removed, ben member active, cat creator active, dan member removed")
	if got := w.text(`SELECT creator_id::text FROM cabals`); got != cat.String() {
		t.Fatalf("cabals.creator_id is %s, want cat", got)
	}
}

func TestACabalWithNoMembersCannotBeJoinedOrRunByItsOldCreator(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("request")
	w.join("ben", made)
	w.ok("ana", leaveRoute(made), "")
	w.requireMembers(made, "ana member removed, ben member removed")
	if got := w.call("ben", "POST /v1/join-codes/"+made.JoinCode+"/join", ""); got.Code != "JoinCodeUnknown" {
		t.Fatalf("joining replied %q", got.Code)
	}
	if got := w.call("ana", "PATCH /v1/cabals/"+made.ID.String(), `{"name":"Mine"}`); got.Code != "NotCabalCreator" {
		t.Fatalf("editing replied %q", got.Code)
	}
}

func TestLeaveIsRefusedWhileMoneyMovesSoSharesAreNotMintedToANonMember(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.treasury.Held = app.Stake{IsMoneyMoving: true}
	if got := w.call("ana", leaveRoute(made), ""); got.Code != "LeaveHoldsShares" {
		t.Fatalf("replied %q", got.Code)
	}
}

func TestACodeLetsAnInvitedPersonStraightIntoAByRequestCabal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("request")
	w.signUp("ben")
	w.ok("ana", "POST /v1/cabals/"+made.ID.String()+"/invites", `{"handle":"ben"}`)
	got := w.ok("ben", "POST /v1/join-codes/"+strings.ToLower(made.JoinCode)+"/join", "")
	if got.Joined != "active" {
		t.Fatalf("joined as %q", got.Joined)
	}
}

func TestNobodyDecidesOrWithdrawsForTheOtherSide(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("request")
	ben, cat := w.join("ben", made), w.signUp("cat")
	w.ok("ana", "POST /v1/cabals/"+made.ID.String()+"/invites", `{"handle":"cat"}`)
	for _, c := range []struct{ who, route, want string }{
		{"ben", accessRoute("POST", made, ben) + "/decision", "AccessRequestNotPending"},
		{"cat", accessRoute("POST", made, ben) + "/decision", "NotCabalCreator"},
		{"ana", accessRoute("POST", made, cat) + "/decision", "AccessRequestNotPending"},
		{"cat", accessRoute("POST", made, uuid.Nil) + "/decision", "NotCabalCreator"},
		{"cat", accessRoute("DELETE", made, cat), "CannotRevokeAccess"},
		{"cat", accessRoute("DELETE", made, ben), "CannotRevokeAccess"},
	} {
		if got := w.call(c.who, c.route, `{"is_accepted":true}`); got.Code != c.want {
			t.Errorf("%s %s replied %q, want %s", c.who, c.route, got.Code, c.want)
		}
	}
	w.ok("ben", accessRoute("DELETE", made, ben), "")
	w.ok("ana", accessRoute("DELETE", made, cat), "")
	w.requireMembers(made, "ana creator active, ben member removed, cat member removed")
}

func TestABlockedPersonLooksUnknownToTheInviter(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.blocks.Blocked[w.signUp("ben")] = true
	got := w.call("ana", "POST /v1/cabals/"+made.ID.String()+"/invites", `{"handle":"ben"}`)
	if got.Code != "UserNotFound" {
		t.Fatalf("replied %q", got.Code)
	}
}

func TestALapsedInviteExpiresOnceAndCanBeSentAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.signUp("ben")
	route := "POST /v1/cabals/" + made.ID.String() + "/invites"
	w.ok("ana", route, `{"handle":"ben"}`)
	w.exec(`UPDATE cabal_members SET expires_at = now() WHERE status = 'invited'`)
	for range 2 {
		if err := w.module.Pollers["cabal.invite_expiry"](t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	w.requireMembers(made, "ana creator active, ben member expired")
	w.ok("ana", route, `{"handle":"ben"}`)
	w.requireEvents("cabal.created", "cabal.access_requested", "cabal.access_decided", "cabal.access_requested")
}

func TestABannedPersonCannotCreateOrJoin(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	w.people.SetStanding(w.signUp("ben"), identity.Banned)
	for route, body := range map[string]string{
		"POST /v1/cabals": createBody("open"), "POST /v1/join-codes/" + made.JoinCode + "/join": "",
	} {
		if got := w.call("ben", route, body); got.Code != "Unauthorized" {
			t.Errorf("%s replied %q", route, got.Code)
		}
	}
	if w.pots.Count() != 1 {
		t.Fatalf("a refused create still made a pot wallet: %d", w.pots.Count())
	}
}

func TestParallelGuessesAndManyAccountsOnOneAddressStayInsideTheLimits(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	unknown := make(chan string, 30)
	w.signUp("ben")
	var wg sync.WaitGroup
	for range cap(unknown) {
		wg.Go(func() { unknown <- w.send(t.Context(), "ben", "GET /v1/join-codes/AAAAAAAA", "", "").Code })
	}
	wg.Wait()
	close(unknown)
	tested := 0
	for code := range unknown {
		if code == "JoinCodeUnknown" {
			tested++
		}
	}
	if tested != 10 {
		t.Fatalf("a burst tested %d codes, want 10", tested)
	}
	for i := range 90 {
		who := "user" + strconv.Itoa(i/10)
		if i%10 == 0 {
			w.signUp(who)
		}
		w.call(who, "GET /v1/join-codes/AAAAAAAA", "")
	}
	w.signUp("cat")
	if got := w.call("cat", "GET /v1/join-codes/"+made.JoinCode, ""); got.Code != "RateLimited" {
		t.Fatalf("a new account on a spent address replied %q", got.Code)
	}
	w.now = w.now.Add(time.Hour)
	w.ok("cat", "GET /v1/join-codes/"+made.JoinCode, "")
}

func TestADeletedPersonLeavesEveryCabalAndABannedCreatorOnlyLosesTheRole(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	ana := made.CreatorID
	ben := w.join("ben", made)
	w.join("cat", made)
	w.deliver("cabal.standing.status", identity.UserAccountStatusChanged{UserID: ana, Standing: identity.Banned})
	w.requireMembers(made, "ana creator active, ben member active, cat member active")
	w.people.SetStanding(ana, identity.Banned)
	w.deliver("cabal.standing.status", identity.UserAccountStatusChanged{UserID: ana, Standing: identity.Banned})
	w.requireMembers(made, "ana member active, ben creator active, cat member active")
	w.people.SetStanding(ben, identity.Deleted)
	w.deliver("cabal.standing.deleted", identity.UserDeleted{UserID: ben})
	w.requireMembers(made, "ana member active, ben member removed, cat creator active")
}

func TestAnOperatorResumeKeepsTheDeficitPause(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUpAdmin()
	made := w.create("open")
	ctx, route := t.Context(), "POST /v1/admin/cabals/"+made.ID.String()
	for _, reason := range []contract.PauseReason{contract.PausedByReconcileDeficit, contract.PausedByStuckSwap} {
		w.do(func(tx *db.Tx) error {
			isNew, err := w.module.Lifecycle.Pause(ctx, tx, made.ID, reason)
			isAgain, _ := w.module.Lifecycle.Pause(ctx, tx, made.ID, reason)
			if !isNew || isAgain {
				t.Errorf("pausing twice for %s reported %v, %v", reason, isNew, isAgain)
			}
			return err
		})
	}
	w.ok("admin", route+"/resume", `{"reason":"swap settled"}`)
	w.requirePaused(made, true)
	w.do(func(tx *db.Tx) error {
		_, err := w.module.Lifecycle.ClearPause(ctx, tx, made.ID, contract.PausedByReconcileDeficit)
		return err
	})
	w.requirePaused(made, false)
	w.ok("admin", "POST /v1/admin/pause", `{"reason":"incident"}`)
	w.requirePaused(made, true)
	if got := w.call("admin", "POST /v1/admin/pause", `{"reason":"incident"}`); got.Code != "AlreadyPaused" {
		t.Fatalf("a second global pause replied %q", got.Code)
	}
	w.ok("admin", "POST /v1/admin/resume", `{"reason":"over"}`)
	w.requirePaused(made, false)
	if got := w.call("admin", "POST /v1/admin/resume", `{"reason":"over"}`); got.Code != "NoOpsPause" {
		t.Fatalf("a second global resume replied %q", got.Code)
	}
	if got := w.text(`SELECT string_agg(payload ->> 'action', ' ' ORDER BY occurred_at)
		FROM events WHERE type = 'admin.action'`); got != "cabal_resume pause_all resume_all" {
		t.Fatalf("the audit reads %q", got)
	}
}

func (w *world) requirePaused(made reply, want bool) {
	w.t.Helper()
	got, err := w.module.Cabals.IsPaused(w.t.Context(), w.uow, made.ID)
	if err != nil || got != want {
		w.t.Fatalf("paused is %v (%v), want %v", got, err, want)
	}
}

func TestABanWaitsForTheMoneyLockAndWindDownClosesOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUpAdmin()
	made := w.create("open")
	key, banned := w.newKey(), make(chan reply, 1)
	w.do(func(tx *db.Tx) error {
		if err := tx.Lock(t.Context(), db.CabalLock, made.ID); err != nil {
			return err
		}
		go func() {
			banned <- w.send(t.Context(), "admin", "POST /v1/admin/cabals/"+made.ID.String()+"/ban", `{"reason":"fraud"}`, key)
		}()
		_, err := tx.Exec(t.Context(), `SELECT pg_sleep(0.2)`)
		select {
		case got := <-banned:
			t.Errorf("the ban did not wait for the fund in flight: %+v", got)
		default:
		}
		return err
	})
	if got := <-banned; got.Code != "" {
		t.Fatalf("the ban replied %q", got.Code)
	}
	for _, want := range []bool{true, false} {
		w.do(func(tx *db.Tx) error {
			isClosed, err := w.module.Lifecycle.MarkWoundDown(t.Context(), tx, made.ID)
			if isClosed != want {
				t.Errorf("wind-down closed: %v, want %v", isClosed, want)
			}
			return err
		})
	}
	w.requireEvents("cabal.created", "cabal.banned", "admin.action", "cabal.wound_down")
}

func TestOnlyABannedCabalIsWindingDownUntilItCloses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	banned := w.create("open")
	w.ok("ana", "POST /v1/cabals", createBody("open"))
	requireWindingDown := func(want ...uuid.UUID) {
		t.Helper()
		if got, err := w.module.Cabals.WindingDown(t.Context(), w.uow); err != nil || !slices.Equal(got, want) {
			t.Errorf("winding down are %v (%v), want %v", got, err, want)
		}
	}
	requireWindingDown()
	w.ban(banned)
	requireWindingDown(banned.ID)
	w.do(func(tx *db.Tx) error {
		_, err := w.module.Lifecycle.MarkWoundDown(t.Context(), tx, banned.ID)
		return err
	})
	requireWindingDown()
}

func TestListingVotersFreezesTheCurrentOnes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	ben := w.join("ben", made)
	for _, mode := range []string{"list", "all", "list"} {
		w.ok("ana", "PATCH /v1/cabals/"+made.ID.String(), `{"voter_mode":"`+mode+`"}`)
		if mode == "list" {
			continue
		}
		w.exec(`UPDATE cabal_members SET can_vote = false WHERE role = 'member'`)
	}
	cat := w.join("cat", made)
	voters, err := w.module.Members.VoterSet(t.Context(), w.uow, made.ID)
	if err != nil || len(voters) != 2 || !slices.Contains(voters, ben) || slices.Contains(voters, cat) {
		t.Fatalf("voters are %v (%v)", voters, err)
	}
}

func TestMembersAreReadBackForOtherModules(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made, ctx, seen := w.create("open"), t.Context(), time.Unix(1_800_000_000, 0)
	ben, cat := w.join("ben", made), w.signUp("cat")
	for _, c := range []struct {
		at   time.Time
		want bool
	}{{seen, true}, {seen.Add(-time.Hour), false}} {
		w.do(func(tx *db.Tx) error {
			isMoved, err := w.module.Members.MarkSeen(ctx, tx, made.ID, ben, c.at)
			if isMoved != c.want {
				t.Errorf("marking %v seen moved the cursor: %v", c.at, isMoved)
			}
			return err
		})
	}
	members, err := w.module.Members.Members(ctx, w.uow, made.ID)
	if err != nil || len(members) != 2 || !members[0].IsCreator || members[1].UserID != ben ||
		!members[1].LastSeenAt.Equal(seen) || members[1].JoinedAt.IsZero() {
		t.Fatalf("members are %+v (%v)", members, err)
	}
	cabals, err := w.module.Members.CabalsOf(ctx, w.uow, ben)
	if err != nil || !slices.Equal(cabals, []uuid.UUID{made.ID}) {
		t.Fatalf("ben is in %v (%v)", cabals, err)
	}
	for id, want := range map[uuid.UUID]bool{ben: true, cat: false} {
		if isMember, err := w.module.Members.IsMember(ctx, w.uow, made.ID, id); err != nil || isMember != want {
			t.Errorf("IsMember is %v (%v), want %v", isMember, err, want)
		}
	}
}

func TestAnEditKeepsTheOtherRulesAndARemovedPictureIsGone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("open")
	route := "/v1/cabals/" + made.ID.String()
	if w.ok("ana", "PUT "+route+"/picture", tinyPNG(t)).PictureURL == nil {
		t.Fatal("the picture is not shown")
	}
	got := w.ok("ana", "PATCH "+route, `{"name":" Chip  bulls ","slippage_bps":50}`)
	if got.Name != "Chip bulls" || got.SlippageBps != 50 || got.Threshold != "majority" || got.PictureURL == nil {
		t.Fatalf("the edit left %+v", got)
	}
	if w.ok("ana", "DELETE "+route+"/picture", "").PictureURL != nil {
		t.Fatal("the picture is still shown")
	}
}

func TestEveryServedRouteIsInTheSpec(t *testing.T) {
	t.Parallel()
	spec, err := os.ReadFile("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for route := range cabal.New(cabal.Deps{}).Routes {
		method, path, _ := strings.Cut(route, " ")
		_, rest, isFound := strings.Cut(string(spec), "\n  "+path+":\n")
		operations, _, _ := strings.Cut(rest, "\n  /")
		if !isFound || !strings.Contains("\n"+operations, "\n    "+strings.ToLower(method)+":\n") {
			t.Errorf("openapi.yaml misses %s", route)
		}
	}
}
