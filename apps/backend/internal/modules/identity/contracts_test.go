package identity_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (w *world) do(fn func(tx *db.Tx) error) {
	w.t.Helper()
	if err := w.uow.Do(w.t.Context(), fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) newUser(name string) uuid.UUID {
	w.t.Helper()
	return w.call(w.signUp(name), "POST /v1/auth/sign-in", "").ID
}

func (w *world) newCabal(creator uuid.UUID, joinCode string) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	if err := w.uow.QueryRow(w.t.Context(), `INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('The pot', $1, $2, 'open', 'all', 'majority', 3600) RETURNING id`, creator, joinCode).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func TestABannedOrDeletedPersonIsNeverReportedActive(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin, ana, ben := w.signUpAdmin(), w.newUser("ana"), w.newUser("ben")
	w.requireDone(w.ban(admin, ana, "spam"))
	w.requireDone(w.call("ben", "DELETE /v1/me", ""))
	for id, want := range map[uuid.UUID]contract.Standing{ana: contract.Banned, ben: contract.Deleted} {
		if got, err := w.module.Users.Standing(t.Context(), w.uow, id); got != want || err != nil {
			t.Errorf("standing %q, %v, want %q", got, err, want)
		}
	}
	if _, err := w.module.Users.Standing(t.Context(), w.uow, uuid.Nil); errs.CodeOf(err) != contract.UserNotFound {
		t.Errorf("a stranger's standing: %v", err)
	}
}

func TestBoardsCanLeaveOutEveryBannedOrDeletedPersonAndNobodyElse(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin, ana, ben := w.signUpAdmin(), w.newUser("ana"), w.newUser("ben")
	w.newUser("cat")
	w.requireDone(w.ban(admin, ana, "spam"))
	w.requireDone(w.call("ben", "DELETE /v1/me", ""))
	got, err := w.module.Users.Unlisted(t.Context(), w.uow)
	if err != nil || len(got) != 2 || !slices.Contains(got, ana) || !slices.Contains(got, ben) {
		t.Fatalf("unlisted %v, %v, want %v and %v", got, err, ana, ben)
	}
}

func TestAnInviteFindsAHandleTypedInAnyCase(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	w.requireOK(w.call("ana", "PUT /v1/me/handle", `{"handle":"ana_m"}`))
	got, err := w.module.Users.ByHandle(t.Context(), w.uow, "Ana_M")
	if err != nil || got.ID != ana || got.Handle != "ana_m" || got.Standing != contract.Active {
		t.Fatalf("found %+v, %v", got, err)
	}
	if _, err := w.module.Users.ByHandle(t.Context(), w.uow, "nobody"); errs.CodeOf(err) != contract.UserNotFound {
		t.Fatalf("an unknown handle: %v", err)
	}
}

func TestProfilesKeepDeletedPeopleSoOldPostsStillResolve(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	w.requireOK(w.call("ana", "PATCH /v1/me", `{"display_name":"Ana"}`))
	w.requireOK(w.uploadNew("ana"))
	w.requireDone(w.call("ben", "DELETE /v1/me", ""))
	got, err := w.module.Users.Profiles(t.Context(), w.uow, []uuid.UUID{ana, ben, uuid.Nil})
	if err != nil || len(got) != 2 {
		t.Fatalf("read %v, %v", got, err)
	}
	if got[ana].DisplayName != "Ana" || got[ana].PhotoURL == "" {
		t.Errorf("ana reads as %+v", got[ana])
	}
	if got[ben] != (contract.Profile{ID: ben, Standing: contract.Deleted}) {
		t.Errorf("a deleted person reads as %+v", got[ben])
	}
}

func TestTurningEveryPushBackOnClearsTheOldSwitches(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	for _, want := range [][]contract.PushKind{{contract.PushMoney, contract.PushReplies}, nil} {
		w.do(func(tx *db.Tx) error { return w.module.Users.SetPushOff(t.Context(), tx, ana, want) })
		got, err := w.module.Users.PushOff(t.Context(), w.uow, []uuid.UUID{ana})
		if err != nil || !slices.Equal(got[ana], want) {
			t.Fatalf("switched off %v, %v, want %v", got[ana], err, want)
		}
	}
}

func TestSigningForAPersonNeverGetsAPotWallet(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal(ana, "AAAAAAAA")
	w.do(func(tx *db.Tx) error {
		return w.module.Wallets.AttachPotWallet(t.Context(), tx, pot, auth.Wallet{ID: "pot", Address: "pot-address"})
	})
	for owner, address := range map[contract.WalletOwner]string{
		contract.OfUser(ana): "address-1", contract.OfCabal(pot): "pot-address",
	} {
		got, err := w.module.Wallets.Get(t.Context(), w.uow, owner)
		if err != nil || got.Address != address || got.Owner != owner {
			t.Errorf("%v has %+v, %v", owner, got, err)
		}
		listed, err := w.module.Wallets.List(t.Context(), w.uow, owner.Kind, uuid.Nil, 10)
		if err != nil || len(listed) != 1 || listed[0].ID != got.ID {
			t.Errorf("%s wallets: %+v, %v", owner.Kind, listed, err)
		}
	}
	for _, owner := range []contract.WalletOwner{contract.OfUser(pot), contract.OfCabal(ana)} {
		if got, err := w.module.Wallets.Get(t.Context(), w.uow, owner); errs.CodeOf(err) != errs.NotFound {
			t.Errorf("%v has %+v, %v", owner, got, err)
		}
	}
}

func TestOneWalletCannotHoldTheMoneyOfTwoPots(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	first, second := w.newCabal(ana, "AAAAAAAA"), w.newCabal(ana, "BBBBBBBB")
	attach := func(pot uuid.UUID) error {
		return w.uow.Do(t.Context(), func(tx *db.Tx) error {
			return w.module.Wallets.AttachPotWallet(
				t.Context(),
				tx,
				pot,
				auth.Wallet{ID: "pot", Address: "pot-address"},
			)
		})
	}
	if err := attach(first); err != nil {
		t.Fatal(err)
	}
	if err := attach(second); err == nil {
		t.Fatal("two pots share one wallet")
	}
	got, isFound, err := w.module.Wallets.ByAddress(t.Context(), w.uow, "pot-address")
	if err != nil || !isFound || got.Owner != contract.OfCabal(first) {
		t.Fatalf("the address belongs to %+v, %v, %v", got, isFound, err)
	}
	if _, isFound, err := w.module.Wallets.ByAddress(t.Context(), w.uow, "stranger"); isFound || err != nil {
		t.Fatalf("a stranger's address: %v, %v", isFound, err)
	}
}

func TestTwoDepositScansCannotBothMoveOneCursor(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	owner := contract.OfUser(w.newUser("ana"))
	wallet, err := w.module.Wallets.Get(t.Context(), w.uow, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		account, from, to string
		isMoved           bool
	}{
		{"usdc", "", "sig-1", true},
		{"usdc", "", "sig-9", false},
		{"usdc", "sig-1", "sig-2", true},
		{"stock", "", "sig-3", true},
	} {
		w.do(func(tx *db.Tx) error {
			isMoved, err := w.module.Wallets.AdvanceCursor(t.Context(), tx, contract.CursorMove{
				WalletID: wallet.ID, TokenAccount: step.account, From: step.from, To: step.to,
			})
			if isMoved != step.isMoved {
				t.Errorf("%+v moved: %v", step, isMoved)
			}
			return err
		})
	}
	wallet, err = w.module.Wallets.Get(t.Context(), w.uow, owner)
	if err != nil || len(wallet.Cursors) != 2 || wallet.Cursors["usdc"] != "sig-2" ||
		wallet.Cursors["stock"] != "sig-3" {
		t.Fatalf("cursors %v, %v", wallet.Cursors, err)
	}
}

func TestAPhoneThatChangesHandsStopsGettingItsOldOwnersPushes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	phone := contract.Device{UserID: ana, Token: "phone", Environment: contract.APNSSandbox}
	tablet := contract.Device{UserID: ben, Token: "tablet", Environment: contract.APNSProduction}
	require := func(want ...contract.Device) {
		t.Helper()
		got, err := w.module.Devices.TokensOf(t.Context(), w.uow, []uuid.UUID{ana, ben})
		slices.SortFunc(got, func(a, b contract.Device) int { return len(a.Token) - len(b.Token) })
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("devices %+v, %v, want %+v", got, err, want)
		}
	}
	register := func(device contract.Device) {
		t.Helper()
		w.do(func(tx *db.Tx) error { return w.module.Devices.Register(t.Context(), tx, device) })
	}
	register(phone)
	register(tablet)
	phone.UserID = ben
	register(phone)
	require(phone, tablet)
	w.do(func(tx *db.Tx) error { return w.module.Devices.RemoveOwn(t.Context(), tx, ana, "phone") })
	require(phone, tablet)
	w.do(func(tx *db.Tx) error { return w.module.Devices.RemoveOwn(t.Context(), tx, ben, "phone") })
	require(tablet)
	register(phone)
	w.do(func(tx *db.Tx) error { return w.module.Devices.Remove(t.Context(), tx, "phone") })
	require(tablet)
	w.do(func(tx *db.Tx) error { return w.module.Devices.DeleteFor(t.Context(), tx, ana) })
	require(tablet)
	w.do(func(tx *db.Tx) error { return w.module.Devices.DeleteFor(t.Context(), tx, ben) })
	require()
}

func TestABlockHidesBothPeopleAndARepeatIsNotANewBlock(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat := w.newUser("ana"), w.newUser("ben"), w.newUser("cat")
	change := func(run func(tx *db.Tx) (bool, error), want bool) {
		t.Helper()
		w.do(func(tx *db.Tx) error {
			isChanged, err := run(tx)
			if isChanged != want {
				t.Errorf("changed: %v, want %v", isChanged, want)
			}
			return err
		})
	}
	block := func(tx *db.Tx) (bool, error) { return w.module.Blocks.Block(t.Context(), tx, ana, ben) }
	unblock := func(tx *db.Tx) (bool, error) { return w.module.Blocks.Unblock(t.Context(), tx, ana, ben) }
	requireHidden := func(from uuid.UUID, want ...uuid.UUID) {
		t.Helper()
		got, err := w.module.Blocks.BlockedEither(t.Context(), w.uow, from)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("hidden %v, %v, want %v", got, err, want)
		}
		for _, other := range []uuid.UUID{ana, ben, cat} {
			isBlocked, err := w.module.Blocks.IsBlockedEither(t.Context(), w.uow, from, other)
			if err != nil || isBlocked != slices.Contains(want, other) {
				t.Errorf("blocked: %v, %v", isBlocked, err)
			}
		}
	}
	change(block, true)
	change(block, false)
	requireHidden(ana, ben)
	requireHidden(ben, ana)
	requireHidden(cat)
	change(unblock, true)
	change(unblock, false)
	requireHidden(ben)
}

func TestOtherModulesRefuseTheTokenOfADeletedAccount(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	if got, err := w.module.Authenticate(t.Context(), "ana"); got != ana || err != nil {
		t.Fatalf("signed in as %v, %v", got, err)
	}
	w.requireDone(w.call("ana", "DELETE /v1/me", ""))
	for token, want := range map[string]errs.Code{"ana": contract.AccountDeleted, "expired": errs.Unauthorized} {
		if _, err := w.module.Authenticate(t.Context(), token); errs.CodeOf(err) != want {
			t.Errorf("token %q: %v, want %s", token, err, want)
		}
	}
}

func TestHasAdminTurnsTrueWithTheFirstAdmin(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.signUp("ana")
	if hasAdmin, err := w.module.Users.HasAdmin(t.Context(), w.uow); err != nil || hasAdmin {
		t.Fatalf("with no admin it says %v, %v", hasAdmin, err)
	}
	w.signUpAdmin()
	if hasAdmin, err := w.module.Users.HasAdmin(t.Context(), w.uow); err != nil || !hasAdmin {
		t.Fatalf("with an admin it says %v, %v", hasAdmin, err)
	}
}
