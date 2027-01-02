package app_test

import (
	"math/big"
	"sync"
	"testing"
	"time"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury"
	treasurycontract "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func (w *world) forgetReplies() {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), "DELETE FROM idempotency_keys")
	must(w.t, err)
}

func inParallel(times int, run func(i int)) {
	var wg sync.WaitGroup
	for i := range times {
		wg.Go(func() { run(i) })
	}
	wg.Wait()
}

func TestAReplayAfterTheIdempotencySweepFindsTheFirstFundEvenInAPause(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	key, body := w.newKey(), `{"amount":"700"}`
	first := w.requireAccepted(w.call(t.Context(), "ana", "fund", key, body))
	w.settle()
	w.forgetReplies()
	w.isPaused = true
	again := w.requireAccepted(w.call(t.Context(), "ana", "fund", key, body))
	w.settle()
	if again.ID != first.ID || w.cash(w.ana) != 300*coin {
		t.Fatalf("the replay opened %s beside %s and left %d", again.ID, first.ID, w.cash(w.ana))
	}
}

func TestParallelFundsCannotSpendTheSameCash(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	keys := []string{w.newKey(), w.newKey(), w.newKey(), w.newKey()}
	var mu sync.Mutex
	accepted := 0
	inParallel(len(keys), func(i int) {
		got := w.call(t.Context(), "ana", "fund", keys[i], `{"amount":"400"}`)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case got.IsAccepted:
			accepted++
		case got.Code != treasurycontract.InsufficientFunds:
			t.Errorf("replied %s", got.Code)
		}
	})
	w.settle()
	if accepted != 2 || w.cash(w.ana) != 200*coin || w.shares(w.ana) != 800*coin {
		t.Fatalf("%d accepted, %d cash, %d shares", accepted, w.cash(w.ana), w.shares(w.ana))
	}
}

func TestWorkersRacingOnEveryStepPayEachPersonOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 0)
	w.openTrade(200 * coin)()
	landed := w.chain.landed
	for _, who := range []string{"ana", "ben"} {
		keys, body := []string{w.newKey(), w.newKey()}, w.cashOutBody(300*coin)
		inParallel(4, func(i int) { w.call(t.Context(), who, "cashouts", keys[i%2], body) })
	}
	for range 8 {
		must(t, w.runTrading(t.Context()))
		inParallel(4, func(int) {
			_ = w.deliver(t.Context())
			_ = w.module.Pollers["treasury.cashout_sweep"](t.Context())
		})
		w.pass()
	}
	w.settle()
	if w.chain.landed-landed != 4 {
		t.Errorf("%d transactions landed, want two sales and two payouts", w.chain.landed-landed)
	}
	if got := w.cash(w.ana) + w.cash(w.ben); got != 2000*coin-2*coin {
		t.Errorf("both hold %d", got)
	}
}

func TestANewFundIsNotPricedByItsOwnMoneyAndRoundsTowardThePot(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 200)
	w.price = 260 * coin
	w.requireAccepted(w.fund("ben", "100"))
	w.settle()
	want := new(big.Int).Div(big.NewInt(100*coin*300*coin), big.NewInt(360*coin)).Int64()
	if w.shares(w.ben) != want {
		t.Fatalf("minted %d shares at a pot of 360, want %d", w.shares(w.ben), want)
	}
}

func TestTokenUnitsAreValuedByTheDisplayedSharesTheyStandFor(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 200)
	w.multiplier = market.Multiplier{Num: 5, Den: 2}
	if got := w.snapshotValue(); got != 400*coin+500*coin {
		t.Fatalf("a token of 2.5 shares puts the pot at %d, want 900 USDC", got)
	}
	w.isSaleFailing = true
	w.requireAccepted(w.cashOut("ana", 300*coin))
	w.settle()
	if want := int64(250 * coin * 300 / 450); w.shares(w.ana) != want {
		t.Errorf("the unsold 250 USDC of stock returned %d shares, want %d", w.shares(w.ana), want)
	}
}

func TestAPriceFromBeforeASplitDoesNotValueTheSplitTokens(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 200)
	w.nextMultiplier = market.NextMultiplier{
		Multiplier: market.Multiplier{Num: 10, Den: 1}, At: w.now().Add(-time.Second),
	}
	w.pricedAt = w.now().Add(-time.Minute)
	waiting := w.requireAccepted(w.fund("ben", "100"))
	must(t, w.round(t.Context()))
	w.requireStatus(waiting.ID, ledger.Landed)
	w.price, w.pricedAt = w.price/10, time.Time{}
	w.settle()
	if w.shares(w.ben) != 100*coin {
		t.Errorf("minted %d shares after the split was priced", w.shares(w.ben))
	}
}

func TestMoneyInALiveTradeStillCountsInThePotAFundIsPricedAgainst(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 0)
	finish := w.openTrade(200 * coin)
	if got := w.snapshotValue(); got != 300*coin {
		t.Errorf("the open trade took the pot to %d", got)
	}
	w.requireAccepted(w.fund("ben", "100"))
	w.settle()
	if w.shares(w.ben) != 100*coin {
		t.Errorf("minted %d shares during a trade", w.shares(w.ben))
	}
	finish()
	w.settle()
}

func TestAFailedPayoutWaitsBeforeItsNextAttempt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 0)
	w.chain.fates = []fate{isRejected}
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	signed := w.chain.signed
	must(t, w.module.Ops.AdvanceCashOut(t.Context(), got.ID))
	_, err := w.uow.Exec(t.Context(), "UPDATE money_ops SET updated_at = $1 WHERE id = $2", w.now(), got.ID)
	must(t, err)
	must(t, w.module.Ops.AdvanceCashOut(t.Context(), got.ID))
	w.requireStatus(got.ID, ledger.Paying)
	if w.chain.signed != signed {
		t.Errorf("signed %d payouts at once after a rejection", w.chain.signed-signed)
	}
	w.settle()
	w.requireStatus(got.ID, ledger.Completed)
}

func TestARejectedAutomaticRefundWaitsBeforeItsNextAttempt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	fundID := w.landUnpriced()
	w.chain.fates = []fate{isRejected}
	w.ban()
	settle := func() {
		must(t, w.module.Ops.AdvanceFund(t.Context(), fundID))
		refunds, err := w.book.Reader.Children(t.Context(), w.uow, fundID)
		must(t, err)
		must(t, w.module.Ops.AdvanceRefund(t.Context(), refunds[0].ID))
	}
	settle()
	settle()
	_, err := w.uow.Exec(t.Context(), "UPDATE money_ops SET updated_at = $1 WHERE parent_id = $2", w.now(), fundID)
	must(t, err)
	signed := w.chain.signed
	settle()
	w.requireStatus(fundID, ledger.Landed)
	if w.chain.signed != signed {
		t.Error("the refund was signed again at once")
	}
	w.pricedAt = time.Time{}
	w.settle()
	w.requireStatus(fundID, ledger.Refunded)
}

func TestARefundThatCannotBeSentYetIsStillAccepted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	fundID := w.landUnpriced()
	w.chain.isPrivyDown = true
	if code := w.refund(fundID); code != "" {
		t.Errorf("the committed refund replied %s", code)
	}
	w.chain.isPrivyDown = false
	w.settle()
	w.requireStatus(fundID, ledger.Refunded)
}

func TestAWindDownRoundWaitsForEveryMemberOfTheOneBefore(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 200)
	w.isTradingOff = true
	slow := w.requireAccepted(w.cashOut("ben", 300*coin))
	w.isSaleFailing = true
	w.ban()
	must(t, w.round(t.Context()))
	ops, err := w.book.Reader.List(t.Context(), w.uow, ledger.OpPage{
		Kind: ledger.OpCashOut, Statuses: []ledger.OpStatus{ledger.Selling}, Limit: 10,
	})
	must(t, err)
	for _, op := range ops {
		if op.UserID == w.ana {
			must(t, w.sell(t.Context(), op, tesla, sliceOf(t, op)[tesla]))
		}
	}
	for range 3 {
		must(t, w.round(t.Context()))
		w.pass()
	}
	w.requireStatus(slow.ID, ledger.Selling)
	if got := w.windDownRounds(); got != 1 {
		t.Errorf("ana is in round %d while ben still sells", got)
	}
	w.isTradingOff, w.isSaleFailing = false, false
	w.settle()
	w.requireEvents("cabal.wound_down", "cabal.wound_down")
}

func TestAFundThatLandsUnpricedWaitsOutsideThePotAndMintsAtTheLaterPrice(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	fundID := w.landUnpriced()
	w.pricedAt = time.Time{}
	w.price *= 2
	if got := w.snapshotValue(); got != 150*coin {
		t.Errorf("the waiting fund moved the pot to %d", got)
	}
	w.settle()
	w.requireStatus(fundID, ledger.Settled)
	if want := int64(40 * coin * 100 / 150); w.shares(w.ben) != want {
		t.Errorf("minted %d, want %d", w.shares(w.ben), want)
	}
}

func TestAFundTheChainRefusesGivesTheHoldBack(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]fate{"TransferRejected": isRejected, "TransferExpired": isDropped} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.chain.fates = []fate{f}
			got := w.requireAccepted(w.fund("ana", "50"))
			w.settle()
			if status, failure := w.statusOf(got.ID); status != ledger.Failed || string(failure) != name {
				t.Errorf("the fund is %s with %s", status, failure)
			}
			if w.cash(w.ana) != 1000*coin {
				t.Errorf("ana has %d", w.cash(w.ana))
			}
		})
	}
}

func TestACashOutWaitsForTheLiveTradeAndThenGetsItsShareOfTheFill(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 0)
	finish := w.openTrade(200 * coin)
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.settle()
	w.requireStatus(got.ID, ledger.Queued)
	if w.shares(w.ana) != 300*coin {
		t.Errorf("a queued cash-out burned shares: %d left", w.shares(w.ana))
	}
	finish()
	w.settle()
	w.requireStatus(got.ID, ledger.Completed)
	if w.cash(w.ana) != 999*coin {
		t.Errorf("ana has %d", w.cash(w.ana))
	}
}

func TestACashOutIsNotPaidWhileASaleIsMissing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 200)
	w.isTradingOff = true
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.settle()
	w.requireStatus(got.ID, ledger.Selling)
}

func TestAPayoutThatFailsIsSentAgainAndPaidOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 0)
	w.chain.fates = []fate{isRejected, isDropped}
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.settle()
	w.requireStatus(got.ID, ledger.Completed)
	if w.cash(w.ana) != 1000*coin {
		t.Errorf("ana has %d", w.cash(w.ana))
	}
}

func TestACashOutWhoseEverySaleFailsGivesTheSharesBackAndPaysNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 600)
	w.isSaleFailing = true
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.settle()
	w.requireStatus(got.ID, ledger.Failed)
	if w.shares(w.ana) != 300*coin || w.cash(w.ana) != 700*coin {
		t.Errorf("ana has %d shares and %d cash", w.shares(w.ana), w.cash(w.ana))
	}
	w.requireEvents("cashout.%", "cashout.started", "cashout.failed")
}

func TestAFailedSaleWaitsForAPriceAndAfterFifteenMinutesUsesTheLastOne(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 200)
	w.isSaleFailing = true
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.pricedAt = w.now().Add(-3 * time.Minute)
	must(t, w.round(t.Context()))
	w.requireStatus(got.ID, ledger.Selling)
	if w.shares(w.ana) != 0 {
		t.Fatalf("returned %d shares with no price", w.shares(w.ana))
	}
	w.settle()
	w.requireStatus(got.ID, ledger.Completed)
	if w.shares(w.ana) != 100*coin {
		t.Errorf("returned %d shares", w.shares(w.ana))
	}
}

func TestACashOutIsNotTrappedByAFeedThatDied(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 200)
	w.pricedAt = w.now().Add(-15 * time.Minute)
	w.requireAccepted(w.cashOut("ana", 300*coin))
}

func TestDustSharesAreNotBurnedForNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 300)
	w.price /= 100
	w.requireAccepted(w.fund("ben", "900"))
	w.settle()
	before := w.shares(w.ana)
	w.isSaleFailing = true
	w.requireAccepted(w.cashOut("ben", w.shares(w.ben)))
	w.settle()
	got := w.requireAccepted(w.cashOut("ana", 1))
	w.settle()
	w.requireStatus(got.ID, ledger.Failed)
	if w.shares(w.ana) != before {
		t.Errorf("%d of %d shares left", w.shares(w.ana), before)
	}
}

func TestHoldingSeesCashInFlightAndSharesPerCabal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 0)
	w.requireAccepted(w.fund("ana", "200"))
	balances := treasury.NewBalances(w.book.Store, w.book.Reader, usdc)
	read := func() (holding treasurycontract.Holding) {
		w.do(func(tx *db.Tx) (err error) {
			must(t, balances.LockUser(t.Context(), tx, w.ana))
			holding, err = balances.Holding(t.Context(), tx, w.ana)
			return err
		})
		return holding
	}
	if got := read(); !got.IsMoneyMoving || !got.IsPotMoneyMoving || got.Cash.Int64() != 700*coin ||
		got.Shares[w.pot].Int64() != 300*coin {
		t.Errorf("mid-fund: %+v", got)
	}
	w.settle()
	if got := read(); got.IsMoneyMoving || got.Cash.Int64() != 500*coin || got.Shares[w.pot].Int64() != 500*coin {
		t.Errorf("after the fund: %+v", got)
	}
	_, err := w.uow.Exec(t.Context(), `INSERT INTO money_ops (kind, status, request_key, asset, amount, user_id)
		VALUES ('onramp', 'opened', 'card', $1, 1, $2)`, usdc, w.ana)
	must(t, err)
	if got := read(); !got.IsMoneyMoving || got.IsPotMoneyMoving {
		t.Errorf("an open card deposit keeps the account, not the membership: %+v", got)
	}
}

func (w *world) ban() {
	w.t.Helper()
	w.status = cabal.WindingDown
	w.do(func(tx *db.Tx) error { return emit(w.t.Context(), tx, cabal.CabalWasBanned{CabalID: w.pot}) })
}

func TestABanPaysEveryMemberRefundsWaitingFundsAndClosesTheCabalOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 300, 200)
	w.pricedAt = w.now().Add(-time.Hour)
	waiting := w.requireAccepted(w.fund("ben", "40"))
	must(t, w.round(t.Context()))
	w.requireStatus(waiting.ID, ledger.Landed)
	w.pricedAt = time.Time{}
	w.ban()
	w.settle()
	w.requireStatus(waiting.ID, ledger.Refunded)
	if w.cash(w.ana) != 999*coin || w.cash(w.ben) != 999*coin || w.shares(w.ana)+w.shares(w.ben) != 0 {
		t.Errorf("ana has %d, ben %d", w.cash(w.ana), w.cash(w.ben))
	}
	w.requireEvents("cabal.wound_down", "cabal.wound_down")
}

func TestABanReleasesAFundThatWasNeverSentAndRefundsOneInFlight(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 0)
	inFlight := w.requireAccepted(w.fund("ana", "100"))
	w.chain.isRPCDown = true
	unsent := w.requireAccepted(w.fund("ben", "100"))
	_, err := w.uow.Exec(t.Context(), "UPDATE chain_txs SET status = 'expired' WHERE op_id = $1", unsent.ID)
	must(t, err)
	_, err = w.uow.Exec(t.Context(), "UPDATE money_ops SET status = 'signing' WHERE id = $1", unsent.ID)
	must(t, err)
	w.chain.isRPCDown = false
	w.ban()
	w.settle()
	w.requireStatus(inFlight.ID, ledger.Refunded)
	w.requireStatus(unsent.ID, ledger.Failed)
	if w.cash(w.ana) != 1000*coin || w.cash(w.ben) != 1000*coin {
		t.Errorf("ana has %d, ben %d", w.cash(w.ana), w.cash(w.ben))
	}
	w.requireEvents("cabal.wound_down", "cabal.wound_down")
}

func (w *world) windDownRounds() (rounds int) {
	w.t.Helper()
	must(w.t, w.uow.QueryRow(w.t.Context(),
		"SELECT count(*) FROM money_ops WHERE request_key LIKE 'winddown:%'").Scan(&rounds))
	return rounds
}

func TestAWindDownKeepsTryingEveryHourUntilTheStockSells(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.invest(300, 0, 200)
	w.isSaleFailing = true
	w.ban()
	w.settle()
	if got := w.windDownRounds(); got < 4 || got > 5 {
		t.Errorf("%d rounds in half an hour, want three and then one an hour", got)
	}
	w.requireEvents("cabal.wound_down")
	w.isSaleFailing = false
	w.wait(time.Hour)
	w.settle()
	w.requireEvents("cabal.wound_down", "cabal.wound_down")
	if w.cash(w.ana) != 998*coin {
		t.Errorf("ana has %d", w.cash(w.ana))
	}
}
