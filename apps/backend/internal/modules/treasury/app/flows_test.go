package app_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestFlow07FundCabalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "07", map[string]func(w *world) errs.Code{
		"ok": func(w *world) errs.Code {
			got := w.requireAccepted(w.fund("ana", "25.5"))
			w.settle()
			w.requireStatus(got.ID, ledger.Settled)
			if w.shares(w.ana) != 25_500_000 {
				w.t.Errorf("minted %d shares", w.shares(w.ana))
			}
			return got.Code
		},
		"InvalidInput": func(w *world) errs.Code {
			for _, amount := range []string{"0.999999", "1.0000001", "-5", "1e3", ""} {
				if got := w.fund("ana", amount); got.Code != errs.InvalidInput {
					w.t.Errorf("%q replied %s", amount, got.Code)
				}
			}
			return w.fund("ana", "ten").Code
		},
		"NotCabalMember": func(w *world) errs.Code {
			w.standing = identity.Banned
			if got := w.fund("ana", "5"); got.Code != "NotCabalMember" {
				w.t.Errorf("a banned person's fund replied %s", got.Code)
			}
			w.standing = identity.Active
			return w.fund("eve", "5").Code
		},
		"InsufficientFunds": func(w *world) errs.Code { return w.fund("ana", "1000.000001").Code },
		"CabalPaused": func(w *world) errs.Code {
			w.isPaused = true
			return w.fund("ana", "5").Code
		},
		"CabalBanned": func(w *world) errs.Code {
			w.status = cabal.WindingDown
			return w.fund("ana", "5").Code
		},
		"PotValueZero": func(w *world) errs.Code {
			w.invest(100, 0, 100)
			w.price = 0
			return w.fund("ana", "5").Code
		},
		"PrivyUnavailable": func(w *world) errs.Code {
			w.chain.isPrivyDown = true
			got := w.fund("ana", "5")
			if w.cash(w.ana) != 1000*coin {
				w.t.Errorf("the hold was kept: %d left", w.cash(w.ana))
			}
			w.requireEvents("cabal.%", "cabal.fund_failed")
			return got.Code
		},
	})
}

func TestFlow14CashOutEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	const stake = 300 * coin
	testOutcomes(t, "14", map[string]func(w *world) errs.Code{
		"ok": func(w *world) errs.Code {
			w.invest(300, 300, 200)
			got := w.requireAccepted(w.cashOut("ana", stake))
			w.settle()
			w.requireStatus(got.ID, ledger.Completed)
			if want := 700*coin + 200*coin + 99*coin; w.cash(w.ana) != int64(want) {
				w.t.Errorf("paid to %d, want what the sale raised: %d", w.cash(w.ana), want)
			}
			return got.Code
		},
		"InvalidInput": func(w *world) errs.Code {
			if got := w.cashOut("ana", 0); got.Code != errs.InvalidInput {
				w.t.Errorf("zero shares replied %s", got.Code)
			}
			return w.cashOut("ana", -1).Code
		},
		"InsufficientShares": func(w *world) errs.Code {
			w.invest(300, 300, 0)
			return w.cashOut("ana", stake+1).Code
		},
		"CashOutInProgress": func(w *world) errs.Code {
			w.invest(300, 300, 200)
			w.requireAccepted(w.cashOut("ana", stake/2))
			return w.cashOut("ana", stake/2).Code
		},
		"CabalPaused": func(w *world) errs.Code {
			w.invest(300, 0, 0)
			w.isPaused = true
			return w.cashOut("ana", stake).Code
		},
		"PriceUnavailable": func(w *world) errs.Code {
			w.invest(300, 0, 200)
			w.openTradeOf(apple, 50*coin)()
			w.settle()
			w.oldPrices = map[string]time.Duration{tesla: time.Hour, apple: 3 * time.Minute}
			if got := w.cashOut("ana", stake); got.Code != "PriceUnavailable" {
				w.t.Errorf("one dead feed hid a stale one: %s", got.Code)
			}
			w.oldPrices = nil
			w.pricedAt = w.now().Add(-151 * time.Second)
			return w.cashOut("ana", stake).Code
		},
		"PotValueChanged": func(w *world) errs.Code {
			w.invest(300, 0, 200)
			body := w.cashOutBody(stake)
			w.price = w.price * 102 / 100
			return w.call(w.t.Context(), "ana", "cashouts", w.newKey(), body).Code
		},
		"PrivyUnavailable": func(w *world) errs.Code {
			return w.payoutSurvives(func(isDown bool) { w.chain.isPrivyDown = isDown })
		},
		"RPCUnavailable": func(w *world) errs.Code {
			return w.payoutSurvives(func(isDown bool) { w.chain.isRPCDown = isDown })
		},
		"SwapFailed": func(w *world) errs.Code {
			w.invest(300, 300, 200)
			w.isSaleFailing = true
			got := w.requireAccepted(w.cashOut("ana", stake))
			w.settle()
			w.requireStatus(got.ID, ledger.Completed)
			w.requireEvents("cashout.%", "cashout.started", "cashout.completed", "cashout.partial")
			if w.cash(w.ana) != 900*coin || w.shares(w.ana) != 100*coin {
				w.t.Errorf("the unsold third left %d cash and %d shares", w.cash(w.ana), w.shares(w.ana))
			}
			return w.failureOf("cashout.partial")
		},
	})
}

func (w *world) failureOf(eventType string) (failure errs.Code) {
	w.t.Helper()
	must(w.t, w.uow.QueryRow(w.t.Context(),
		"SELECT payload ->> 'failure' FROM events WHERE type = $1", eventType).Scan(&failure))
	return failure
}

func (w *world) payoutSurvives(setDown func(isDown bool)) errs.Code {
	w.t.Helper()
	w.invest(300, 0, 0)
	setDown(true)
	got := w.requireAccepted(w.cashOut("ana", 300*coin))
	w.pass()
	err := w.module.Ops.AdvanceCashOut(w.t.Context(), got.ID)
	setDown(false)
	w.settle()
	w.requireStatus(got.ID, ledger.Completed)
	if w.cash(w.ana) != 1000*coin {
		w.t.Errorf("paid to %d", w.cash(w.ana))
	}
	return errs.CodeOf(err)
}

func (w *world) landUnpriced() (fundID uuid.UUID) {
	w.t.Helper()
	w.invest(100, 0, 50)
	w.pricedAt = w.now().Add(-time.Hour)
	fundID = w.requireAccepted(w.fund("ben", "40")).ID
	must(w.t, w.round(w.t.Context()))
	w.requireStatus(fundID, ledger.Landed)
	return fundID
}

func (w *world) refund(fundID uuid.UUID) errs.Code {
	w.t.Helper()
	_, err := w.module.Ops.RefundFundTransfer(w.t.Context(), app.RefundOrder{
		AdminID: w.outsider, FundID: fundID, Reason: "no price",
	})
	if err != nil {
		return errs.CodeOf(err)
	}
	return ""
}

func (w *world) refundFails(f fate) errs.Code {
	w.t.Helper()
	fundID := w.landUnpriced()
	w.chain.fates = []fate{f}
	if code := w.refund(fundID); code != "" {
		return code
	}
	w.settle()
	w.requireStatus(fundID, ledger.Landed)
	refunds, err := w.book.Reader.Children(w.t.Context(), w.uow, fundID)
	must(w.t, err)
	_, failure := w.statusOf(refunds[0].ID)
	if code := w.refund(fundID); code != "" {
		w.t.Errorf("the rerun was refused: %s", code)
	}
	w.settle()
	w.requireStatus(fundID, ledger.Refunded)
	if w.cash(w.ben) != 1000*coin {
		w.t.Errorf("ben got back %d", w.cash(w.ben))
	}
	return failure
}

func TestFlow40RefundEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "40", map[string]func(w *world) errs.Code{
		"ok": func(w *world) errs.Code {
			fundID := w.landUnpriced()
			code := w.refund(fundID)
			w.settle()
			w.requireStatus(fundID, ledger.Refunded)
			if w.cash(w.ben) != 1000*coin {
				w.t.Errorf("ben got back %d", w.cash(w.ben))
			}
			w.requireEvents("%refund%", "cabal.fund_refunded")
			w.requireEvents("admin.%", "admin.action")
			return code
		},
		"NotFound": func(w *world) errs.Code { return w.refund(uuid.Max) },
		"FundRefundNotLanded": func(w *world) errs.Code {
			fund := w.requireAccepted(w.fund("ana", "40"))
			w.settle()
			return w.refund(fund.ID)
		},
		"FundRefundPriceable": func(w *world) errs.Code {
			fundID := w.landUnpriced()
			w.pricedAt = time.Time{}
			return w.refund(fundID)
		},
		"FundRefundTreasuryLow": func(w *world) errs.Code {
			fundID := w.landUnpriced()
			key := addressOf(w.pot) + " " + usdc
			held := w.chain.balances[key]
			w.chain.balances[key] = ledger.NewAmount(40*coin - 1)
			defer func() { w.chain.balances[key] = held }()
			return w.refund(fundID)
		},
		"FundRefundRejected": func(w *world) errs.Code { return w.refundFails(isRejected) },
		"FundRefundExpired":  func(w *world) errs.Code { return w.refundFails(isDropped) },
	})
}

func TestARequestWithoutASignInMovesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if got := w.fund("stranger", "5"); got.Code != errs.Unauthorized {
		t.Fatalf("replied %s", got.Code)
	}
}
