package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "deposit-a", w.alice, 10_000))
	must(t, w.deposit(ctx, "deposit-b", w.bob, 10_000))
	must(t, w.fund(ctx, "fund-a", w.alice, 6_000))
	must(t, w.fund(ctx, "fund-b", w.bob, 3_000))
	must(t, w.trade(ctx, "buy", w.newProposal(ctx, contract.Buy, 3_000), contract.Buy, 3_000))
	must(t, w.cashOut(ctx, "cash-out-b", w.bob, 3_000))
	must(t, w.bounce(ctx, "stray", 77))
	must(t, w.withdraw(ctx, "withdraw-a", w.alice, 1_000))
	w.check()

	alice, bob, pot := contract.User(w.alice), contract.User(w.bob), contract.Cabal(w.pot)
	for what, c := range map[string]struct{ got, want int64 }{
		"alice's cash":             {w.balance(alice, contract.Wallet, usdc), 10_000 - 6_000 - 1_000},
		"alice's shares":           {w.balance(alice, contract.Shares, contract.SharesOf(w.pot)), 6_000},
		"bob's cash":               {w.balance(bob, contract.Wallet, usdc), 7_000 + 2_000 + 333*3},
		"bob's shares":             {w.balance(bob, contract.Shares, contract.SharesOf(w.pot)), 0},
		"the pot's cash":           {w.balance(pot, contract.Treasury, usdc), 4_000},
		"the pot's stock":          {w.balance(pot, contract.Treasury, stock), 1_001 - 333},
		"the pot's quarantine":     {w.balance(pot, contract.Quarantine, usdc), 0},
		"the pot's leaving slices": {w.balance(pot, contract.CashOut, usdc), 0},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", what, c.got, c.want)
		}
	}

	net, err := w.Net(ctx, w.uow, w.pot, uuid.Nil, time.Unix(0, 0), time.Unix(1<<33, 0))
	must(t, err)
	if net.In.String() != "9000" || net.Out.String() != "2999" {
		t.Errorf("net flow: %s in, %s out", net.In, net.Out)
	}
	holders, err := w.Holders(ctx, w.uow, w.pot)
	must(t, err)
	if len(holders) != 1 || holders[0].UserID != w.alice {
		t.Errorf("holders: %v", holders)
	}
	w.requireActivityInOrder(ctx)
}

func (w *world) requireActivityInOrder(ctx context.Context) {
	w.t.Helper()
	last, err := w.CabalSeq(ctx, w.uow, w.pot)
	must(w.t, err)
	first, err := w.Activity(ctx, w.uow, w.pot, last+1, 5)
	must(w.t, err)
	rest, err := w.Activity(ctx, w.uow, w.pot, first[len(first)-1].CabalSeq, 100)
	must(w.t, err)
	all := slices.Concat(first, rest)
	if int64(len(all)) != last {
		w.t.Fatalf("%d rows of activity for %d postings", len(all), last)
	}
	for i, row := range all {
		if row.CabalSeq != last-int64(i) {
			w.t.Errorf("row %d has sequence %d", i, row.CabalSeq)
		}
	}
}
