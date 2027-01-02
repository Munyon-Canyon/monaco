package funding_test

import (
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/fundingtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type outcomes = map[string]func(w *world) string

func TestFlow05CryptoDepositEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "05", false, outcomes{
		"ok": func(w *world) string {
			w.chain.Pay(w.outside, w.ana.address, usdc, 5_000_000)
			got := w.webhook(w.t.Context(), webhookSecret, w.ana.address)
			must(w.t, w.relay(w.t.Context()))
			w.require("cash", w.cash(w.ana), 5_000_000)
			return got.outcome()
		},
		"Unauthorized": func(w *world) string {
			got := w.webhook(w.t.Context(), "guess", w.ana.address)
			w.require("events", w.events(), "[]")
			return got.outcome()
		},
		"RPCUnavailable": func(w *world) string {
			w.chain.Pay(w.outside, w.ana.address, usdc, 5_000_000)
			w.webhook(w.t.Context(), webhookSecret, w.ana.address)
			w.chain.IsRPCDown = true
			err := w.relay(w.t.Context())
			if !errs.IsRetryable(err) {
				w.t.Error("the bus would not retry")
			}
			w.chain.IsRPCDown = false
			w.settle()
			w.require("cash once the RPC is back", w.cash(w.ana), 5_000_000)
			return string(errs.CodeOf(err))
		},
	})
}

func (w *world) newSession() reply { return w.call(w.ana, "POST /v1/onramp/sessions", payout{}) }

func (w *world) exchange(linkToken string) reply {
	return w.send(w.t.Context(), "", "POST /v1/onramp/sessions/exchange", "", payout{"link_token": linkToken})
}

func (w *world) report(p person, session reply, status string) reply {
	return w.call(p, "PATCH /v1/onramp/sessions/"+session.ID.String(), payout{"status": status})
}

func TestFlow06CardDepositEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "06", false, outcomes{
		"ok": func(w *world) string {
			session := w.newSession()
			w.exchange(session.LinkToken)
			got := w.report(w.ana, session, "confirmed")
			w.require("sessions", w.ops("onramp"), "[confirmed]")
			w.require("cash", w.cash(w.ana), 0)
			return got.outcome()
		},
		"OnrampLinkInvalid": func(w *world) string {
			session := w.newSession()
			w.require("first use", w.exchange(session.LinkToken).outcome(), "ok")
			w.require("unknown link", w.exchange("guess").outcome(), "OnrampLinkInvalid")
			return w.exchange(session.LinkToken).outcome()
		},
		"OnrampLinkExpired": func(w *world) string {
			session := w.newSession()
			w.pass(15 * time.Minute)
			w.require("before the sweep", w.exchange(session.LinkToken).outcome(), "OnrampLinkExpired")
			must(w.t, w.app.WatchDeposits(w.t.Context()))
			w.require("sessions", w.ops("onramp"), "[expired]")
			return w.exchange(session.LinkToken).outcome()
		},
		"OnrampInvalidTransition": func(w *world) string {
			session := w.newSession()
			w.require("unopened", w.report(w.ana, session, "submitted").outcome(), "OnrampInvalidTransition")
			w.exchange(session.LinkToken)
			w.require("first report", w.report(w.ana, session, "submitted").outcome(), "ok")
			w.require("same report again", w.report(w.ana, session, "submitted").outcome(), "ok")
			return w.report(w.ana, session, "cancelled").outcome()
		},
		"Forbidden": func(w *world) string {
			session := w.newSession()
			w.exchange(session.LinkToken)
			return w.report(w.newPerson(), session, "cancelled").outcome()
		},
	})
}

func TestFlow08BounceEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	held := func(w *world) string {
		must(w.t, w.app.DetectExternalDeposit(w.t.Context(), w.wallet(w.pot)))
		w.require("events", w.events(), "[]")
		got := w.ops("bounce")
		w.require("bounces", len(got), 1)
		return got[0][len("held "):]
	}
	testOutcomes(t, "08", false, outcomes{
		"ok": func(w *world) string {
			w.chain.Pay(w.outside, w.pot.address, usdc, 5_000_000)
			w.webhook(w.t.Context(), webhookSecret, w.pot.address)
			w.settle()
			w.require("sender", w.chain.Balance(w.outside, usdc), 0)
			w.require("bounces", w.ops("bounce"), "[bounced]")
			return "ok"
		},
		"Dust": func(w *world) string {
			w.chain.Pay(w.outside, w.pot.address, usdc, 9_999)
			got := held(w)
			w.settle()
			w.require("quarantine", w.quarantined(usdc), 9_999)
			return got
		},
		"UnknownAsset": func(w *world) string {
			w.chain.Pay(w.outside, w.pot.address, junk, 1_000_000)
			got := held(w)
			w.settle()
			w.require("quarantine", w.quarantined(junk), 0)
			w.require("paused", w.isPaused(), false)
			return got
		},
		"BounceFailed": func(w *world) string {
			w.chain.Fates = []fundingtest.Fate{fundingtest.IsRejected, fundingtest.IsDropped, fundingtest.IsRejected}
			w.chain.Pay(w.outside, w.pot.address, usdc, 5_000_000)
			w.webhook(w.t.Context(), webhookSecret, w.pot.address)
			w.settle()
			w.settle()
			w.require("attempts", w.chain.Signed, 3)
			w.require("sponsorships released", len(w.chain.Released), 3)
			w.require("quarantine", w.quarantined(usdc), 5_000_000)
			if w.alerts.Len() == 0 {
				w.t.Error("nobody was alerted")
			}
			return w.ops("bounce")[0][len("failed "):]
		},
	})
}

func TestFlow15WithdrawEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	funded := func(run func(w *world) string) func(w *world) string {
		return func(w *world) string {
			w.deposit(w.ana, 5_000_000)
			got := run(w)
			w.require("cash and held", []int64{w.cash(w.ana), w.held(w.ana)}, "[5000000 0]")
			w.require("signed", w.chain.Signed, 0)
			return got
		}
	}
	testOutcomes(t, "15", false, outcomes{
		"ok": func(w *world) string {
			w.deposit(w.ana, 5_000_000)
			got := w.withdraw(w.ana, "5", w.outside)
			w.settle()
			w.require("received", w.chain.Balance(w.outside, usdc), 5_000_000)
			w.require("cash", w.cash(w.ana), 0)
			return got.outcome()
		},
		"InvalidInput": funded(func(w *world) string {
			for _, amount := range []string{"0", "-1", "1.0000001"} {
				w.require("unconfirmed "+amount, w.redeem(w.ana, amount, w.outside, w.ana.id).outcome(), "InvalidInput")
			}
			return w.authorize(w.ana, "0", w.outside).outcome()
		}),
		"InvalidAddress": funded(func(w *world) string {
			for _, to := range []string{"nowhere", w.newPerson().address, w.pot.address} {
				w.require("unconfirmed "+to, w.redeem(w.ana, "1", to, w.ana.id).outcome(), "InvalidAddress")
				w.require("confirmed "+to, w.authorize(w.ana, "1", to).outcome(), "InvalidAddress")
			}
			return "InvalidAddress"
		}),
		"WithdrawToOwnWallet": funded(func(w *world) string {
			return w.authorize(w.ana, "1", w.ana.address).outcome()
		}),
		"InsufficientFunds": funded(func(w *world) string {
			got := w.withdraw(w.ana, "5.000001", w.outside)
			w.require("the confirmation stays usable", w.ops("withdraw"), "[authorized]")
			return got.outcome()
		}),
		"PrivyUnavailable": funded(func(w *world) string {
			w.chain.IsPrivyDown = true
			got := w.withdraw(w.ana, "5", w.outside)
			w.require("withdrawals", w.ops("withdraw"), "[failed PrivyUnavailable]")
			w.require("events", w.events(), "[deposit.credited withdrawal.failed]")
			return got.outcome()
		}),
		"ReauthRequired": funded(func(w *world) string {
			const route = "POST /v1/me/withdrawals/authorizations"
			stale := "Bearer " + w.token(w.ana, 5*time.Minute+time.Second)
			return w.send(w.t.Context(), stale, route, w.newKey(), payout{"amount": "1", "address": w.outside}).
				outcome()
		}),
		"StepUpRequired": funded(func(w *world) string {
			w.require("no confirmation", w.call(w.ana, "POST /v1/me/withdrawals",
				payout{"amount": "1", "address": w.outside}).outcome(), "StepUpRequired")
			someoneElse := w.authorize(w.newPerson(), "1", w.outside).AuthorizationID
			w.require("another person's", w.redeem(w.ana, "1", w.outside, someoneElse).outcome(), "StepUpRequired")
			lapsed := w.authorize(w.ana, "1", w.outside).AuthorizationID
			w.pass(10 * time.Minute)
			return w.redeem(w.ana, "1", w.outside, lapsed).outcome()
		}),
		"StepUpMismatch": funded(func(w *world) string {
			id := w.authorize(w.ana, "1", w.outside).AuthorizationID
			w.require("other amount", w.redeem(w.ana, "2", w.outside, id).outcome(), "StepUpMismatch")
			return w.redeem(w.ana, "1", fundingtest.Address(201), id).outcome()
		}),
	})
}
