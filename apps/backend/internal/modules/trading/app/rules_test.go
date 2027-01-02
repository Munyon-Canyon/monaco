package app_test

import (
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

func fundedWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.seed(usdc, 10_000)
	return w
}

func (w *world) together(runs ...func() error) {
	w.t.Helper()
	failures := make([]error, len(runs))
	var all sync.WaitGroup
	for i, run := range runs {
		all.Go(func() { failures[i] = run() })
	}
	all.Wait()
	for _, err := range failures {
		w.must(err)
	}
}

func TestTwoProposalsPassedTogetherTradeOneAfterTheOther(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	first, second := w.propose(ledger.Buy, 6_000, 10_000), w.propose(ledger.Buy, 3_000, 10_000)
	w.together(
		func() error { return w.pass(t.Context(), first) }, func() error { return w.pass(t.Context(), second) },
	)
	live, waiting := w.latest(first), w.latest(second)
	if live.Status != ledger.Created {
		live, waiting = waiting, live
	}
	w.requireStatus(live.ID, ledger.Created)
	w.requireStatus(waiting.ID, ledger.Waiting)
	w.settle()
	w.settle()
	w.requireStatus(live.ID, ledger.Confirmed)
	w.requireStatus(waiting.ID, ledger.Confirmed)
	w.requireBalance(ledger.Treasury, usdc, 1_000)
	w.check()
}

func TestAProposalDeliveredTwiceTradesOnce(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	proposal := w.propose(ledger.Buy, 3_000, 10_000)
	again := func() error { return w.pass(t.Context(), proposal) }
	w.together(again, again)
	w.settle()
	w.must(again())
	w.settle()
	w.requireBalance(ledger.Treasury, usdc, 7_000)
	w.requireEvents("trade.submitted", "trade.confirmed", "proposal.executed")
	w.check()
}

func TestTwoPollersSendOneSwap(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	op := w.buy(3_000)
	tick := func() error { return w.poll(t.Context()) }
	w.together(tick, tick, tick)
	w.together(tick, tick, tick)
	w.requireStatus(op.ID, ledger.Confirmed)
	if sent := w.chain.sentCount(); sent != 1 {
		t.Fatalf("%d swaps reached the chain", sent)
	}
	w.check()
}

func TestASignerThatLostItsLeaseDropsItsBytes(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	op := w.buy(3_000)
	isOvertaken := false
	w.jupiter.OnQuote(func() {
		if !isOvertaken {
			isOvertaken = true
			w.expireLeases()
			w.must(w.poll(t.Context()))
		}
	})
	if err := w.poll(t.Context()); err == nil {
		t.Fatal("the slow signer saved its swap too")
	}
	w.settle()
	w.requireStatus(op.ID, ledger.Confirmed)
	if w.chain.signedCount() != 2 || w.chain.sentCount() != 1 {
		t.Fatalf("%d signed and %d sent", w.chain.signedCount(), w.chain.sentCount())
	}
	w.check()
}

func TestATradeWaitsForAQueuedCashOut(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	cashOut := w.openCashOut(ledger.Queued, nil)
	op := w.buy(3_000)
	w.settle()
	w.requireStatus(op.ID, ledger.Waiting)
	w.requireBalance(ledger.Venue, usdc, 0)
	w.do(func(tx *db.Tx) error {
		_, err := w.book.Store.Move(t.Context(), tx, cashOut, ledger.Queued, ledger.Failed, nil)
		return err
	})
	w.settle()
	w.requireStatus(op.ID, ledger.Confirmed)
	w.check()
}

func TestAVoidedProposalNeverTrades(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	voided := w.propose(ledger.Buy, 3_000, 10_000)
	w.exec(`UPDATE proposals SET status = 'voided' WHERE id = $1`, voided)
	w.must(w.pass(t.Context(), voided))
	w.buy(1_000)
	waiting := w.buy(3_000)
	w.exec(`UPDATE proposals SET status = 'voided' WHERE id = $1`, waiting.ProposalID)
	w.settle()
	w.settle()
	w.requireStatus(waiting.ID, ledger.Failed)
	w.requireBalance(ledger.Treasury, usdc, 9_000)
	if got := w.retryCode(w.ana, waiting.ID); got != string(contract.SwapNotRetryable) {
		t.Fatalf("retrying a voided trade replied %s", got)
	}
	w.check()
}

func TestTheTradeCapIsCheckedAgainstThePotNow(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(stock, 1_000)
	for amount, want := range map[int64]ledger.OpStatus{1_301: ledger.Blocked, 1_300: ledger.Created} {
		proposal := w.propose(ledger.Buy, amount, 1_000)
		w.must(w.pass(t.Context(), proposal))
		w.requireStatus(w.latest(proposal).ID, want)
		w.settle()
	}
	w.check()
}

func TestTheCapValuesStockByItsShareMultiplierAtThatMoment(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(stock, 10_000)
	w.market.next = market.NextMultiplier{Multiplier: market.Multiplier{Num: 4, Den: 1}, At: w.now().Add(time.Hour)}
	require := func(amount int64, want ledger.OpStatus) {
		t.Helper()
		proposal := w.propose(ledger.Buy, amount, 1_000)
		w.must(w.pass(t.Context(), proposal))
		w.requireStatus(w.latest(proposal).ID, want)
	}
	require(4_001, ledger.Blocked)
	w.wait(2 * time.Hour)
	require(7_001, ledger.Blocked)
	require(7_000, ledger.Created)
	w.check()
}

func TestACappedTradeWaitsForPrices(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(stock, 1_000)
	w.market.isUnpriced = true
	proposal := w.propose(ledger.Buy, 1_000, 1_000)
	w.must(w.pass(t.Context(), proposal))
	w.settle()
	w.requireStatus(w.latest(proposal).ID, ledger.Waiting)
	w.market.isUnpriced = false
	w.settle()
	w.requireStatus(w.latest(proposal).ID, ledger.Confirmed)
	w.check()
}

func TestABannedCabalDoesNotStartATrade(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.exec(
		`UPDATE cabals SET status = 'winding_down', banned_at = now(), wind_down_started_at = now() WHERE id = $1`,
		w.pot,
	)
	if got := w.blockedBuy(3_000); got != string(contract.CabalPaused) {
		t.Fatalf("the trade was blocked with %s", got)
	}
}

func TestASwapThatJupiterChangedIsNeverSigned(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(terms *jupiter.SwapTerms)
		want   errs.Code
	}{
		"spends more":         {func(s *jupiter.SwapTerms) { s.InputAmount = big.NewInt(3_001) }, contract.SwapFailed},
		"pays someone else":   {func(s *jupiter.SwapTerms) { s.OutputOwner = "thief" }, contract.SwapFailed},
		"buys another asset":  {func(s *jupiter.SwapTerms) { s.OutputMint = gold }, contract.SwapFailed},
		"allows more slip":    {func(s *jupiter.SwapTerms) { s.MinOutput = big.NewInt(989) }, contract.PriceMoved},
		"spends from another": {func(s *jupiter.SwapTerms) { s.Owner = "other" }, contract.SwapFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fundedWorld(t)
			w.jupiter.Tamper(c.change)
			if got := w.failedBuy("trade.failed"); got != string(c.want) || w.chain.signedCount() != 0 {
				t.Fatalf("failed with %s after %d signatures", got, w.chain.signedCount())
			}
			w.check()
		})
	}
}

func TestAQuoteFarBelowTheMarketIsRefused(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.jupiter.SetRate(usdc, stock, 1, 4)
	if got := w.failedBuy("trade.failed"); got != string(contract.PriceMoved) || w.chain.signedCount() != 0 {
		t.Fatalf("failed with %s after %d signatures", got, w.chain.signedCount())
	}
}

func TestInputTheSwapDidNotSpendReturnsToThePot(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.chain.distort = func(_, received *big.Int) []ledger.Delta {
		return []ledger.Delta{delta(usdc, big.NewInt(-2_900)), delta(stock, received)}
	}
	w.buy(3_000)
	w.settle()
	w.requireBalance(ledger.Treasury, usdc, 7_100)
	w.requireBalance(ledger.Venue, usdc, 0)
	w.check()
}

func TestAnExpiredSwapReleasesItsReserveOnlyOnceProven(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.chain.isDropped = true
	op := w.buy(3_000)
	w.settle()
	w.chain.height += 151
	w.settle()
	w.requireStatus(op.ID, ledger.Submitted)
	w.requireBalance(ledger.Venue, usdc, 3_000)
	w.wait(30 * time.Second)
	w.settle()
	w.requireStatus(op.ID, ledger.Failed)
	w.requireBalance(ledger.Treasury, usdc, 10_000)
	w.check()
}

func TestTwoMembersWhoRetryTogetherGetOneSwap(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	bob := w.signUp("bob")
	w.join(bob)
	failed := w.failedSwap()
	var got [2]app.Swap
	press := func(i int, userID uuid.UUID) func() error {
		return func() (err error) {
			got[i], err = w.app.RetryTrade(t.Context(), userID, failed)
			return err
		}
	}
	w.together(press(0, w.ana), press(1, bob))
	if got[0].ID == uuid.Nil || got[0].ID != got[1].ID {
		t.Fatalf("the two presses got %v", got)
	}
	w.requireBalance(ledger.Venue, usdc, 3_000)
	w.settle()
	w.requireBalance(ledger.Treasury, usdc, 7_000)
	w.check()
}

func TestWhatCannotBeRetried(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(w *world) uuid.UUID{
		"a blocked trade": func(w *world) uuid.UUID { return w.buy(20_000).ID },
		"a cash-out sale": func(w *world) uuid.UUID {
			w.seed(stock, 100)
			w.market.state[stock] = market.Paused
			cashOut := w.openCashOut(ledger.Selling, map[string]int64{stock: 100})
			w.settle()
			return w.children(cashOut)[stock].ID
		},
		"an attempt already retried twice": func(w *world) uuid.UUID {
			first := w.failedSwap()
			for range 2 {
				w.chain.rejection = "no"
				w.retryCode(w.ana, w.latest(w.op(first).ProposalID).ID)
				w.settle()
			}
			return first
		},
		"a trade of a paused cabal": func(w *world) uuid.UUID {
			failed := w.failedSwap()
			w.pause()
			return failed
		},
		"a trade while another is live": func(w *world) uuid.UUID {
			failed := w.failedSwap()
			w.buy(1_000)
			return failed
		},
		"a trade while a cash-out is queued": func(w *world) uuid.UUID {
			failed := w.failedSwap()
			w.openCashOut(ledger.Queued, nil)
			return failed
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fundedWorld(t)
			swap := prepare(w)
			if got := w.retryCode(w.ana, swap); got != string(contract.SwapNotRetryable) {
				t.Fatalf("replied %s", got)
			}
			w.check()
		})
	}
}

func TestACashOutSellsEachStockOnceOutOfItsOwnSlice(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(stock, 1_000)
	w.seed(gold, 1_000)
	w.pause()
	cashOut := w.openCashOut(ledger.Selling, map[string]int64{usdc: 50, stock: 100, gold: 200})
	other := w.openCashOutOf("other", stock, 300)
	started := func() error {
		return w.deliver(
			t.Context(),
			"trading.cashout_sell",
			treasury.CashOutStarted{CashOutID: cashOut, CabalID: w.pot},
		)
	}
	w.together(started, started)
	if sells := w.children(cashOut); sells[stock].Units.Big().Int64() != 100 || sells[gold].Units.Big().Int64() != 200 {
		t.Fatalf("the sells are %v", sells)
	}
	w.settle()
	w.must(started())
	w.settle()
	if len(w.children(cashOut)) != 2 || len(w.children(other)) != 1 {
		t.Fatal("a settled slice was sold again, or the sweep missed a slice")
	}
	w.requireBalance(ledger.Treasury, stock, 600)
	w.requireBalance(ledger.CashOut, stock, 0)
	w.requireBalance(ledger.CashOut, usdc, 50+297+594+891)
	w.check()
}

func (w *world) openCashOutOf(name, mint string, units int64) uuid.UUID {
	w.t.Helper()
	ana := w.ana
	w.ana = w.signUp(name)
	defer func() { w.ana = ana }()
	return w.openCashOut(ledger.Selling, map[string]int64{mint: units})
}

func TestAFailedSaleLeavesTheUnitsForTreasuryToReturn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		breakIt func(w *world)
		want    errs.Code
	}{
		"rejected on chain": {func(w *world) { w.chain.rejection = "no" }, contract.SwapFailed},
		"no route":          {func(w *world) { w.jupiter.RemoveRoutes() }, contract.NoRoute},
		"asset paused":      {func(w *world) { w.market.state[stock] = market.Paused }, contract.AssetPaused},
		"asset untradable":  {func(w *world) { w.market.state[stock] = market.Untradable }, contract.AssetUntradable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fundedWorld(t)
			w.seed(stock, 1_000)
			c.breakIt(w)
			cashOut := w.openCashOut(ledger.Selling, map[string]int64{stock: 100})
			w.settle()
			sale := w.children(cashOut)[stock]
			w.requireStatus(sale.ID, ledger.Failed)
			if got := w.code(sale.ID); got != c.want {
				t.Fatalf("failed with %s", got)
			}
			w.requireBalance(ledger.CashOut, stock, 100)
			if got := w.events(); got[len(got)-1] != "trade.failed" {
				t.Fatalf("treasury was not told: %v", got)
			}
			w.check()
		})
	}
}

func TestASwapThatTookTooMuchIsHeldForAnOperator(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(stock, 1_000)
	w.chain.distort = func(_, received *big.Int) []ledger.Delta {
		return []ledger.Delta{delta(stock, big.NewInt(-130)), delta(usdc, received)}
	}
	cashOut := w.openCashOut(ledger.Selling, map[string]int64{stock: 100})
	w.settle()
	sale := w.children(cashOut)[stock]
	w.requireStatus(sale.ID, ledger.Stuck)
	resolve := func() error {
		w.resolve(sale.ID, ledger.Confirmed)
		return nil
	}
	w.together(resolve, resolve)
	w.requireStatus(sale.ID, ledger.Confirmed)
	w.requireBalance(ledger.Treasury, stock, 870)
	w.requireBalance(ledger.CashOut, stock, 0)
	w.requireBalance(ledger.CashOut, usdc, 297)
	w.check()
}

func TestAnOperatorSettlesASlowSwapOnlyAsTheChainSays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rejection string
		refused   ledger.OpStatus
		allowed   ledger.OpStatus
	}{
		"landed":   {"", ledger.Failed, ledger.Confirmed},
		"rejected": {"no", ledger.Confirmed, ledger.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fundedWorld(t)
			w.chain.rejection = c.rejection
			op := w.buy(3_000)
			w.must(w.poll(t.Context()))
			if got := w.resolve(op.ID, c.allowed); got != string(contract.SwapNotStuck) {
				t.Fatalf("a fresh swap replied %s", got)
			}
			w.wait(11 * time.Minute)
			if got := w.resolve(op.ID, c.refused); got != string(errs.InvalidInput) {
				t.Fatalf("the wrong resolution replied %s", got)
			}
			w.requireStatus(op.ID, ledger.Submitted)
			if got := w.resolve(op.ID, c.allowed); got != "ok" {
				t.Fatalf("the right resolution replied %s", got)
			}
			w.settle()
			w.requireStatus(op.ID, c.allowed)
			w.check()
		})
	}
}

func TestAnUndecidedSwapCannotBeForced(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.chain.isDropped = true
	op := w.buy(3_000)
	w.must(w.poll(t.Context()))
	w.wait(11 * time.Minute)
	for _, resolution := range []ledger.OpStatus{ledger.Failed, ledger.Confirmed} {
		if got := w.resolve(op.ID, resolution); got != string(errs.InvalidInput) {
			t.Fatalf("%s replied %s", resolution, got)
		}
	}
	w.requireStatus(op.ID, ledger.Submitted)
	w.check()
}

func TestADisplayQuoteNamesItsFailure(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	quote, err := w.module.Quotes.Quote(t.Context(), stock, contract.Sell, big.NewInt(10))
	w.must(err)
	if quote.OutAmount.Int64() != 30 {
		t.Fatalf("10 units quote at %s", quote.OutAmount)
	}
	w.jupiter.RemoveRoutes()
	if _, err := w.module.Quotes.Quote(
		t.Context(),
		stock,
		contract.Buy,
		big.NewInt(10),
	); errs.CodeOf(
		err,
	) != contract.NoRoute {
		t.Fatal(err)
	}
	w.jupiter.SetDown(true)
	_, err = w.module.Quotes.Quote(t.Context(), stock, contract.Buy, big.NewInt(10))
	if errs.CodeOf(err) != contract.JupiterUnavailable {
		t.Fatal(err)
	}
}

func TestAnUnlistedStrayMintDoesNotStopTheCabal(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.chain.distort = func(spent, received *big.Int) []ledger.Delta {
		return []ledger.Delta{
			delta(usdc, new(big.Int).Neg(spent)), delta(stock, received),
			delta("DUST", big.NewInt(2)), delta("DUST", big.NewInt(3)),
		}
	}
	stuck := w.buy(3_000)
	w.settle()
	w.requireStatus(stuck.ID, ledger.Stuck)
	if got := w.resolve(stuck.ID, ledger.Confirmed); got != "ok" {
		t.Fatalf("two deltas of one stray mint could not be resolved: %s", got)
	}
	w.requireBalance(ledger.Treasury, "DUST", 5)
	w.chain.distort = nil
	w.resume()
	proposal := w.propose(ledger.Buy, 100, 5_000)
	w.must(w.pass(t.Context(), proposal))
	w.settle()
	w.requireStatus(w.latest(proposal).ID, ledger.Confirmed)
	cashOut := w.openCashOut(ledger.Selling, map[string]int64{stock: 10, "DUST": 5})
	w.settle()
	sells := w.children(cashOut)
	w.requireStatus(sells[stock].ID, ledger.Confirmed)
	w.requireStatus(sells["DUST"].ID, ledger.Failed)
	w.check()
}

func TestATradeThatNeverGetsAPriceIsBlockedInsteadOfTradingMuchLater(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(gold, 100)
	w.market.isUnpriced = true
	proposal := w.propose(ledger.Buy, 100, 5_000)
	w.must(w.pass(t.Context(), proposal))
	w.settle()
	op := w.latest(proposal)
	w.requireStatus(op.ID, ledger.Waiting)
	w.wait(2 * time.Hour)
	w.settle()
	w.requireStatus(op.ID, ledger.Blocked)
	w.market.isUnpriced = false
	w.settle()
	w.requireStatus(op.ID, ledger.Blocked)
	w.check()
}

func TestARetryWithoutAPriceMayBePressedAgain(t *testing.T) {
	t.Parallel()
	w := fundedWorld(t)
	w.seed(gold, 100)
	w.chain.rejection = "no"
	proposal := w.propose(ledger.Buy, 100, 5_000)
	w.must(w.pass(t.Context(), proposal))
	w.settle()
	failed := w.latest(proposal).ID
	w.requireStatus(failed, ledger.Failed)
	w.market.isUnpriced = true
	if got := w.retryCode(w.ana, failed); got != string(contract.PriceUnavailable) {
		t.Fatalf("replied %s", got)
	}
	w.market.isUnpriced = false
	if got := w.retryCode(w.ana, failed); got != "ok" {
		t.Fatalf("replied %s", got)
	}
}
