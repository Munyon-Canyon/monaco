//go:build faultpoints

package funding_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/fundingtest"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type crashCase struct {
	setup func(w *world)
	run   func(ctx context.Context, w *world) error
	fates []fundingtest.Fate
}

func (w *world) try(ctx context.Context) error {
	if err := w.poll(ctx); err != nil {
		return err
	}
	return w.poll(ctx)
}

func depositCase() crashCase {
	return crashCase{
		setup: func(w *world) { w.chain.Pay(w.outside, w.ana.address, usdc, 5_000_000) },
		run: func(ctx context.Context, w *world) error {
			w.webhook(ctx, webhookSecret, w.ana.address)
			return w.try(ctx)
		},
	}
}

func bounceCase(fates ...fundingtest.Fate) crashCase {
	return crashCase{
		fates: fates,
		setup: func(w *world) { w.chain.Pay(w.outside, w.pot.address, usdc, 5_000_000) },
		run: func(ctx context.Context, w *world) error {
			w.webhook(ctx, webhookSecret, w.pot.address)
			return w.try(ctx)
		},
	}
}

func withdrawCase(fates ...fundingtest.Fate) crashCase {
	return crashCase{
		fates: fates,
		setup: func(w *world) { w.deposit(w.ana, 5_000_000) },
		run: func(ctx context.Context, w *world) error {
			body := payout{"amount": "3", "address": w.outside}
			bearer := "Bearer " + w.token(w.ana, 0)
			authorized := w.send(ctx, bearer, "POST /v1/me/withdrawals/authorizations",
				"00000000-0000-4000-8000-00000000000a", body)
			body["authorization_id"] = authorized.AuthorizationID
			w.send(ctx, bearer, "POST /v1/me/withdrawals", "00000000-0000-4000-8000-00000000000b", body)
			return w.try(ctx)
		},
	}
}

func (w *world) finish(c crashCase) string {
	w.t.Helper()
	w.restart()
	_, err := w.uow.Exec(w.t.Context(), `DELETE FROM idempotency_keys`)
	must(w.t, err)
	must(w.t, c.run(w.t.Context(), w))
	w.settle()
	return fmt.Sprint(w.ops("deposit"), w.ops("bounce"), w.ops("withdraw"), w.cash(w.ana), w.held(w.ana),
		w.quarantined(usdc), w.chain.Balance(w.outside, usdc))
}

func (c crashCase) prepare(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	c.setup(w)
	w.chain.Fates = append([]fundingtest.Fate{}, c.fates...)
	return w
}

func survive(t *testing.T, point faultpoint.Point, c crashCase) {
	t.Helper()
	want := c.prepare(t).finish(c)
	for nth := 1; ; nth++ {
		w := c.prepare(t)
		ctx, fuse := faultpoint.Arm(t.Context(), point, nth)
		err := c.run(ctx, w)
		if !fuse.IsBlown() {
			must(t, err)
			if nth == 1 {
				t.Fatalf("the flow never passes %s", point)
			}
			return
		}
		if _, isCrash := errors.AsType[faultpoint.CrashError](err); !isCrash {
			t.Fatalf("the process went on after it crashed: %v", err)
		}
		w.require(fmt.Sprintf("after crash %d at %s", nth, point), w.finish(c), want)
	}
}

func crashOutcomes(points []faultpoint.Point, cases ...crashCase) outcomes {
	produce := outcomes{}
	for _, point := range points {
		produce["crash:"+string(point)] = func(w *world) string {
			for _, c := range cases {
				survive(w.t, point, c)
			}
			return "crash:" + string(point)
		}
	}
	return produce
}

func TestFlow05SurvivesEveryListedCrash(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "05", true, crashOutcomes(
		[]faultpoint.Point{faultpoint.AfterPublish, faultpoint.BeforeCommit}, depositCase()))
}

func TestFlow08SurvivesEveryListedCrash(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "08", true, crashOutcomes(
		[]faultpoint.Point{faultpoint.BeforeCommit, faultpoint.AfterSign, faultpoint.AfterBroadcast},
		bounceCase(), bounceCase(fundingtest.IsRejected), bounceCase(fundingtest.IsDropped)))
}

func TestFlow15SurvivesEveryListedCrash(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "15", true, crashOutcomes(
		[]faultpoint.Point{faultpoint.AfterSign, faultpoint.BeforeCommit, faultpoint.AfterBroadcast},
		withdrawCase(),
		withdrawCase(fundingtest.IsRejected),
		withdrawCase(fundingtest.IsDropped),
		withdrawCase(fundingtest.LandsLate),
	))
}
