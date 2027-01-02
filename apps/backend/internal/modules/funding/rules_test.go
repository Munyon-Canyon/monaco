package funding_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/fundingtest"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func atOnce(times int, run func(i int)) {
	var all sync.WaitGroup
	for i := range times {
		all.Go(func() { run(i) })
	}
	all.Wait()
}

func TestTheWebhookReportsEachKnownWalletOnceAndNeverCreditsByItself(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.webhook(t.Context(), webhookSecret, w.ana.address, w.outside, w.ana.address)
	w.require("events", w.events(), "[wallet.balance_rose]")
	w.settle()
	w.require("cash", w.cash(w.ana), 0)
}

func TestScansAtTheSameMomentCreditOneDepositOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for range 3 {
		w.chain.Pay(w.outside, w.ana.address, usdc, 1_000_000)
		w.chain.Pay(w.outside, w.pot.address, usdc, 2_000_000)
	}
	ana, pot := w.wallet(w.ana), w.wallet(w.pot)
	atOnce(6, func(int) {
		if err := w.app.CreditDeposit(t.Context(), ana); err != nil {
			t.Error(err)
		}
		if err := w.app.DetectExternalDeposit(t.Context(), pot); err != nil {
			t.Error(err)
		}
	})
	w.require("cash", w.cash(w.ana), 3_000_000)
	w.require("quarantine", w.quarantined(usdc), 6_000_000)
	w.settle()
	w.require("bounced back", w.chain.Balance(w.outside, usdc), -3_000_000)
}

func TestAMintThatIsNotUSDCIsNeverCreditedToAPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.chain.Pay(w.outside, w.ana.address, stock, 1_000_000)
	w.settle()
	w.require("ops and events", []any{w.ops("deposit"), w.events()}, "[[] []]")
}

func (w *world) book3rdParty(want contract.OpenOp, signature string) {
	w.t.Helper()
	ctx := w.t.Context()
	must(w.t, w.uow.Do(ctx, func(tx *db.Tx) error {
		op, _, err := w.book.Store.Open(ctx, tx, want)
		if err != nil {
			return err
		}
		lease, _, err := w.book.Store.Lease(ctx, tx, op.ID, want.Status)
		if err != nil {
			return err
		}
		_, err = w.book.Store.SaveSigned(ctx, tx, op.ID, lease, contract.SignedTx{
			Bytes: []byte("tx"), Signature: signature, LastValidBlockHeight: 1,
		})
		return err
	}))
}

func TestOnlyAnInflowItsSenderBooksIsSkipped(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	other := w.newPot()
	fund := contract.OpenOp{
		Kind: contract.OpFund, Status: contract.Created, RequestKey: "fund", UserID: w.ana.id, CabalID: w.pot.id,
		Asset: usdc, Amount: contract.NewAmount(1_000_000),
	}
	w.book3rdParty(fund, w.chain.Pay("ana's fund", w.pot.address, usdc, 1_000_000))
	fund.RequestKey = "fund 2"
	w.book3rdParty(fund, w.chain.Pay("a fund of the first pot", other.address, usdc, 2_000_000))
	w.book3rdParty(contract.OpenOp{
		Kind: contract.OpCashOut, Status: contract.Paying, RequestKey: "cash out", UserID: w.ana.id, CabalID: w.pot.id,
		Asset: contract.SharesOf(w.pot.id), Units: contract.NewAmount(1),
	}, w.chain.Pay("ana's payout", w.ana.address, usdc, 3_000_000))
	w.book3rdParty(contract.OpenOp{
		Kind: contract.OpWithdraw, Status: contract.Created, RequestKey: "withdraw", UserID: w.ana.id, Asset: usdc,
		Amount: contract.NewAmount(4_000_000), Destination: w.ana.address,
	}, w.chain.Pay("a withdrawal", w.ana.address, usdc, 4_000_000))

	for _, pot := range []person{w.pot, other} {
		must(t, w.app.DetectExternalDeposit(t.Context(), w.wallet(pot)))
	}
	must(t, w.app.CreditDeposit(t.Context(), w.wallet(w.ana)))
	w.require("quarantine of the funded pot", w.quarantined(usdc), 0)
	w.require("quarantine of the other pot",
		w.balance(contract.Cabal(other.id), contract.Quarantine, usdc), 2_000_000)
	w.require("cash", w.cash(w.ana), 4_000_000)
}

func TestABounceWithADeadDeliveryIsStartedByTheReconcileTick(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.chain.Pay(w.outside, w.pot.address, stock, 70_000)
	must(t, w.app.DetectExternalDeposit(t.Context(), w.wallet(w.pot)))
	must(t, w.app.ReconcileTreasury(t.Context()))
	must(t, w.app.ConfirmTransfers(t.Context()))
	w.require("bounces", w.ops("bounce"), "[bounced]")
	w.require("sender", w.chain.Balance(w.outside, stock), 0)
}

func TestMoneyWithNoSenderIsKeptAsideAndNotSentToNobody(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.chain.Pay("", w.pot.address, usdc, 5_000_000)
	w.settle()
	w.require("bounces", w.ops("bounce"), "[held SenderUnknown]")
	w.require("signed", w.chain.Signed, 0)
}

func TestAPotShortOnChainIsPausedOnTheSecondTickUntilItIsWhole(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tick := func(wantPaused bool) {
		t.Helper()
		must(t, w.app.ReconcileTreasury(t.Context()))
		w.require("paused", w.isPaused(), wantPaused)
	}
	w.chain.Pay("", w.pot.address, usdc, 5_000_000)
	tick(false)
	w.chain.Lose(w.pot.address, usdc, 9_999)
	tick(false)
	tick(false)
	w.chain.Lose(w.pot.address, usdc, 1)
	tick(false)
	tick(true)
	w.app.Memory, w.app.Now = nil, w.now
	w.restart()
	tick(true)
	w.chain.Lose(w.pot.address, usdc, -10_000)
	tick(false)
}

func TestAPostingOrATransferInFlightIsNotReadAsADeficit(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := t.Context()
	w.chain.Pay(w.outside, w.pot.address, usdc, 5_000_000)
	w.settle()
	stake := 0
	w.chain.OnBalances = func() {
		stake++
		must(t, w.uow.Do(ctx, func(tx *db.Tx) error {
			if err := w.book.Store.LockCabal(ctx, tx, w.pot.id); err != nil {
				return err
			}
			op, _, err := w.book.Store.Open(ctx, tx, contract.OpenOp{
				Kind: contract.OpBounce, Status: contract.Held, RequestKey: "late " + time.Duration(stake).String(),
				CabalID: w.pot.id, Asset: usdc, Amount: contract.NewAmount(1_000_000),
			})
			if err != nil {
				return err
			}
			pot, amount := contract.Cabal(w.pot.id), contract.NewAmount(1_000_000)
			return w.book.Store.Post(
				ctx,
				tx,
				contract.Txn{OpID: op.ID, Kind: contract.BounceDetect, Entries: []contract.Entry{
					{Owner: pot, Account: contract.External, Asset: usdc, Amount: amount.Neg()},
					{Owner: pot, Account: contract.Quarantine, Asset: usdc, Amount: amount},
				}},
			)
		}))
	}
	for range 3 {
		must(t, w.app.ReconcileTreasury(ctx))
	}
	w.require("paused by postings that raced the chain read", w.isPaused(), false)

	w.chain.OnBalances = nil
	w.book3rdParty(contract.OpenOp{
		Kind: contract.OpFund, Status: contract.Created, RequestKey: "fund", UserID: w.ana.id, CabalID: w.pot.id,
		Asset: usdc, Amount: contract.NewAmount(1),
	}, "in flight")
	for range 3 {
		must(t, w.app.ReconcileTreasury(ctx))
	}
	w.require("paused with a transfer in flight", w.isPaused(), false)
}

func TestTwoWithdrawalsAtOnceCannotSpendTheSameCash(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	ids := []uuid.UUID{
		w.authorize(w.ana, "3", w.outside).AuthorizationID, w.authorize(w.ana, "3", w.outside).AuthorizationID,
	}
	got := make([]string, len(ids))
	token := "Bearer " + w.token(w.ana, 0)
	keys := []string{w.newKey(), w.newKey()}
	atOnce(len(ids), func(i int) {
		got[i] = w.send(t.Context(), token, "POST /v1/me/withdrawals", keys[i],
			payout{"amount": "3", "address": w.outside, "authorization_id": ids[i]}).outcome()
	})
	slices.Sort(got)
	w.require("outcomes", got, "[InsufficientFunds ok]")
	w.settle()
	w.require("received", w.chain.Balance(w.outside, usdc), 3_000_000)
}

func TestOneConfirmationPaysOnceHoweverOftenItIsSent(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	id := w.authorize(w.ana, "1", w.outside).AuthorizationID
	token := "Bearer " + w.token(w.ana, 0)
	keys := make([]string, 6)
	for i := range keys {
		keys[i] = w.newKey()
	}
	atOnce(len(keys), func(i int) {
		got := w.send(t.Context(), token, "POST /v1/me/withdrawals", keys[i],
			payout{"amount": "1", "address": w.outside, "authorization_id": id})
		if got.outcome() != "ok" {
			t.Errorf("replied %d %s", got.Status, got.Code)
		}
	})
	w.settle()
	w.pass(time.Hour)
	w.require("a late replay", w.redeem(w.ana, "1", w.outside, id).State, "confirmed")
	w.settle()
	w.require("received", w.chain.Balance(w.outside, usdc), 1_000_000)
	w.require("signed", w.chain.Signed, 1)
}

func TestOnlyASmallWithdrawalToAKnownAddressSkipsTheStepUp(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000_000)
	quick := func(key, amount string) reply {
		return w.send(t.Context(), "Bearer "+w.token(w.ana, time.Hour), "POST /v1/me/withdrawals", key,
			payout{"amount": amount, "address": w.outside})
	}
	w.withdraw(w.ana, "1", w.outside)
	w.require("before the first one landed", quick(w.newKey(), "1").outcome(), "StepUpRequired")
	w.settle()
	w.require("over the limit", quick(w.newKey(), "1000.000001").outcome(), "StepUpRequired")
	key := w.newKey()
	w.require("at the limit", quick(key, "1000").State, "submitted")
	_, err := w.uow.Exec(t.Context(), `DELETE FROM idempotency_keys`)
	must(t, err)
	w.settle()
	w.require("the same key after the sweep", quick(key, "1000").State, "confirmed")
	w.require("the same key for another amount", w.send(t.Context(), "Bearer "+w.token(w.ana, 0),
		"POST /v1/me/withdrawals", w.newKey(), payout{"amount": "1", "address": w.outside}).outcome(), "ok")
	w.settle()
	w.require("received", w.chain.Balance(w.outside, usdc), 1_002_000_000)
}

func TestTheHoldStaysUntilTheTransferIsProvenDead(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	w.chain.Fates = []fundingtest.Fate{fundingtest.IsDropped}
	w.withdraw(w.ana, "5", w.outside)
	w.chain.Advance(1_000)
	must(t, w.app.ConfirmTransfers(t.Context()))
	w.require("held after one miss", w.held(w.ana), 5_000_000)
	w.pass(31 * time.Second)
	must(t, w.app.ConfirmTransfers(t.Context()))
	w.require("cash after the proof", w.cash(w.ana), 5_000_000)
	w.require("withdrawals", w.ops("withdraw"), "[failed WithdrawFailed]")
	w.require("sponsorships released", len(w.chain.Released), 1)
	w.check()
}

func TestAWithdrawalSavedWhileTheNetworkIsDownIsSentLaterAndNotRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	w.chain.IsSendDown = true
	w.require("state", w.withdraw(w.ana, "5", w.outside).State, "submitted")
	w.chain.IsSendDown = false
	w.settle()
	w.require("received", w.chain.Balance(w.outside, usdc), 5_000_000)
}

func TestARefusedSponsorshipReleasesTheHold(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	w.chain.SignError = errs.New(errs.RateLimited, "over the sponsor budget")
	w.require("outcome", w.withdraw(w.ana, "5", w.outside).outcome(), "RateLimited")
	w.require("cash", w.cash(w.ana), 5_000_000)
}

func TestALinkTokenIsGivenOnceAndNeverStored(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	session := w.newSession()
	var isStored bool
	must(t, w.uow.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM money_ops m WHERE m::text LIKE '%' || $1 || '%')
		OR EXISTS (SELECT FROM idempotency_keys k WHERE convert_from(k.response_body, 'UTF8') LIKE '%' || $1 || '%')
		OR EXISTS (SELECT FROM events e WHERE e::text LIKE '%' || $1 || '%')`, session.LinkToken).Scan(&isStored))
	w.require("stored in the clear", isStored, false)
	_, err := w.app.CreateOnrampSession(t.Context(), w.ana.id, "key")
	must(t, err)
	_, err = w.app.CreateOnrampSession(t.Context(), w.ana.id, "key")
	w.require("same key", errs.CodeOf(err), errs.Conflict)
	w.require("an unlisted status", w.report(w.ana, session, "expired").outcome(), "InvalidInput")
	w.require(
		"a withdrawal is no session",
		w.report(w.ana, reply{ID: w.authorize(w.ana, "1", w.outside).AuthorizationID},
			"failed").outcome(),
		"NotFound",
	)
}

func TestATopUpFillsToTheTargetOnceForCallersAtTheSameMoment(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.chain.SOL[w.pot.address] = 1_999_999
	w.chain.Fates = []fundingtest.Fate{fundingtest.LandsLate}
	atOnce(4, func(int) {
		if err := w.module.TopUps.EnsureRent(t.Context(), w.pot.address); err != nil {
			t.Error(err)
		}
	})
	w.require("lamports", w.chain.SOL[w.pot.address], 4_000_000)
	must(t, w.module.TopUps.EnsureRent(t.Context(), w.pot.address))
	w.require("the book", w.ops("deposit"), "[]")
}

func TestTheFourthTopUpInADayIsRefusedAndAlerted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for range 3 {
		must(t, w.app.EnsureRent(t.Context(), w.pot.address))
		w.chain.SOL[w.pot.address] = 0
	}
	w.clock = w.started
	w.require("outcome", errs.CodeOf(w.app.EnsureRent(t.Context(), w.pot.address)), "TopUpLimit")
	if w.alerts.Len() == 0 {
		t.Error("nobody was alerted")
	}
}

func TestATopUpLeftBehindIsSettledSoTheNextOneCanStart(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		fate     fundingtest.Fate
		released int
	}{"landed": {fundingtest.Lands, 0}, "rejected": {fundingtest.IsRejected, 1}, "dropped": {fundingtest.IsDropped, 1}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.chain.IsSendDown, w.chain.Fates = true, []fundingtest.Fate{c.fate}
			w.require("outcome", errs.CodeOf(w.app.EnsureRent(t.Context(), w.pot.address)), "RPCUnavailable")
			w.chain.IsSendDown = false
			w.settle()
			w.require("released", len(w.chain.Released), c.released)
			must(t, w.app.EnsureRent(t.Context(), w.pot.address))
			w.require("lamports", w.chain.SOL[w.pot.address], 4_000_000)
		})
	}
}

func TestStockDustIsJudgedByThePriceOfAWholeTokenAfterASplit(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.chain.Pay(w.outside, w.pot.address, stock, 3_999)
	w.settle()
	w.chain.Pay(w.outside, w.pot.address, stock, 4_000)
	w.settle()
	w.require("bounces", w.ops("bounce"), "[held Dust bounced]")
}

func TestAPassingFaultWhileSigningDoesNotFailTheWithdrawal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.deposit(w.ana, 5_000_000)
	w.chain.SignError = errs.New(errs.Internal, "connection reset")
	w.require("state", w.withdraw(w.ana, "5", w.outside).State, "signing")
	w.require("held", w.held(w.ana), 5_000_000)
	w.lapseLeases()
	must(t, w.app.ConfirmTransfers(t.Context()))
	w.require("after another fault", w.ops("withdraw"), "[signing]")
	w.chain.SignError = nil
	w.lapseLeases()
	w.settle()
	w.require("received", w.chain.Balance(w.outside, usdc), 5_000_000)
}

func TestAnAddressAnotherPersonUsedStillNeedsTheStepUp(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ben := w.newPerson()
	w.deposit(w.ana, 1_000_000)
	w.deposit(ben, 1_000_000)
	w.withdraw(w.ana, "1", w.outside)
	w.settle()
	w.require("ben's withdrawal", w.redeem(ben, "1", w.outside, uuid.Nil).outcome(), "StepUpRequired")
}
