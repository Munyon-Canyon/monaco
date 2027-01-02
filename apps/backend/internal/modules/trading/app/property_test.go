package app_test

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"testing"
	"time"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

func TestRandomTradesAndSalesKeepTheBookEqualToTheChain(t *testing.T) {
	t.Parallel()
	for seed := range uint64(6) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()
			w := fundedWorld(t)
			w.seed(stock, 3_000)
			random := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // a repeatable test sequence
			for range 25 {
				w.randomStep(random)
				w.check()
			}
			w.chain.rejection, w.chain.received, w.chain.stray, w.chain.isDropped = "", nil, false, false
			w.chain.height += 1_000
			for range 4 {
				w.wait(time.Minute)
				w.settle()
				w.resolveEveryStuckSwap()
			}
			w.requireBalance(ledger.Venue, usdc, 0)
			w.requireBalance(ledger.Venue, stock, 0)
			w.check()
		})
	}
}

func (w *world) randomStep(random *rand.Rand) {
	w.t.Helper()
	w.chain.rejection, w.chain.received, w.chain.stray = "", nil, false
	w.chain.isDropped = random.IntN(6) == 0
	switch random.IntN(5) {
	case 0:
		w.chain.rejection = "no"
	case 1:
		w.chain.received = func(least *big.Int) *big.Int { return least.Sub(least, big.NewInt(1)) }
	case 2:
		w.chain.stray = true
	}
	w.cabal.isPaused = false
	side := ledger.Buy
	if random.IntN(2) == 0 {
		side = ledger.Sell
	}
	proposal := w.propose(side, random.Int64N(3_000)+10, 5_000)
	w.must(w.pass(w.t.Context(), proposal))
	if units := w.balance(ledger.Treasury, stock) / 10; random.IntN(3) == 0 && units > 0 {
		w.openCashOutOf(fmt.Sprint("leaver-", w.keys), stock, units)
	}
	w.must(w.poll(w.t.Context()))
	w.must(w.poll(w.t.Context()))
	w.resolveEveryStuckSwap()
}

func (w *world) resolveEveryStuckSwap() {
	w.t.Helper()
	stuck, err := w.book.Reader.List(w.t.Context(), w.uow, ledger.OpPage{
		Kind: ledger.OpSwap, Statuses: []ledger.OpStatus{ledger.Stuck}, Limit: 100,
	})
	w.must(err)
	for _, op := range stuck {
		if got := w.resolve(op.ID, ledger.Confirmed); got != "ok" {
			w.t.Fatalf("resolving a stuck swap replied %s", got)
		}
	}
}
