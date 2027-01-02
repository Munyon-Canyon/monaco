package app_test

import (
	"testing"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(600, 200, 400)
	if got := w.snapshotValue(); got != 800*coin {
		t.Fatalf("the pot is worth %d", got)
	}
	out := w.requireAccepted(w.cashOut("ben", 200*coin))
	w.settle()
	w.requireStatus(out.ID, ledger.Completed)

	for what, c := range map[string]struct{ got, want int64 }{
		"ana's shares": {w.shares(w.ana), 600 * coin},
		"ben's shares": {w.shares(w.ben), 0},
		"ben's cash":   {w.cash(w.ben), 800*coin + 100*coin + 99*coin},
		"pot cash":     {w.balance(ledger.Cabal(w.pot), ledger.Treasury, usdc), 300 * coin},
		"pot stock":    {w.balance(ledger.Cabal(w.pot), ledger.Treasury, tesla), 150 * coin},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", what, c.got, c.want)
		}
	}
	w.requireEvents("ca%", "cabal.fund_submitted", "cabal.fund_submitted", "cabal.funded", "cabal.funded",
		"cashout.started", "cashout.completed")
}

func (w *world) invest(ana, ben, stock int64) {
	w.t.Helper()
	for who, usd := range map[string]int64{"ana": ana, "ben": ben} {
		if usd > 0 {
			w.requireAccepted(w.fund(who, ledger.NewAmount(usd).String()))
		}
	}
	w.settle()
	if stock > 0 {
		w.openTrade(stock * coin)()
		w.settle()
	}
}
