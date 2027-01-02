package app_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app/apptest"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow, people := t.Context(), db.New(testkit.DB(t)), apptest.NewPeople()
	pots := &apptest.Treasury{IsPriced: true}
	a := app.App{
		UoW: uow, People: people, Admins: people, Blocks: apptest.Blocks{}, Wallets: apptest.Wallets{},
		PotWallets: &apptest.PotWallets{}, Balances: pots, Pots: pots,
		Pictures: &apptest.Pictures{}, GlobalPause: apptest.GlobalPause{},
		Guesses: app.NewGuessLimit(func() time.Time { return time.Unix(0, 0) }),
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ana, ben := people.SignUp(t, uow, "ana"), people.SignUp(t, uow, "ben")
	made, err := a.CreateCabal(ctx, ana, "key", domain.Terms{Name: "Tech bulls", Rules: contract.Rules{
		JoinMode: contract.JoinByRequest, VoterMode: contract.EveryoneVotes, Threshold: contract.Majority,
		ProposalExpirySeconds: 3600, SlippageBps: 100, MaxTradeBps: 10_000,
	}})
	must(err)
	joined, err := a.JoinCabal(ctx, app.Guesser{UserID: ben}, made.JoinCode)
	must(err)
	if joined.CabalID != made.ID || joined.IsMember {
		t.Fatalf("joined as %+v", joined)
	}
	must(a.DecideAccess(ctx, app.Access{CabalID: made.ID, UserID: ben, ActorID: ana}, true))
	must(a.LeaveCabal(ctx, made.ID, ana, uuid.Nil))
	got, err := a.Reader().Cabal(ctx, uow, made.ID)
	must(err)
	if got.CreatorID != ben || got.Status != contract.Active {
		t.Fatalf("after the creator left the cabal reads %+v", got)
	}
}
