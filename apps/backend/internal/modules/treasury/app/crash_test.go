//go:build faultpoints

package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type ending struct {
	anaCash, benCash, anaShares, benShares int64
	landed                                 int
	events                                 string
}

func (w *world) ending() ending {
	w.t.Helper()
	var types string
	must(w.t, w.uow.QueryRow(w.t.Context(),
		"SELECT coalesce(string_agg(type, ' ' ORDER BY type), '') FROM events").Scan(&types))
	return ending{w.cash(w.ana), w.cash(w.ben), w.shares(w.ana), w.shares(w.ben), w.chain.landed, types}
}

func crashFlows() map[string]func(w *world) func(ctx context.Context) {
	return map[string]func(w *world) func(ctx context.Context){
		"07": func(w *world) func(ctx context.Context) {
			key := w.newKey()
			return func(ctx context.Context) { w.call(ctx, "ana", "fund", key, `{"amount":"40"}`) }
		},
		"14": func(w *world) func(ctx context.Context) {
			w.invest(300, 300, 200)
			key, body := w.newKey(), w.cashOutBody(300*coin)
			return func(ctx context.Context) { w.call(ctx, "ana", "cashouts", key, body) }
		},
		"40": func(w *world) func(ctx context.Context) {
			order := app.RefundOrder{AdminID: w.outsider, FundID: w.landUnpriced(), Reason: "no price"}
			return func(ctx context.Context) { _, _ = w.module.Ops.RefundFundTransfer(ctx, order) }
		},
	}
}

func (w *world) runWithCrash(run func(ctx context.Context), point faultpoint.Point, nth int) (isCrashed bool) {
	w.t.Helper()
	ctx, fuse := faultpoint.Arm(w.t.Context(), point, nth)
	run(ctx)
	for range 6 {
		if fuse.IsBlown() {
			break
		}
		_ = w.round(ctx)
		w.pass()
	}
	isCrashed = fuse.IsBlown()
	w.restart()
	w.forgetReplies()
	w.pass()
	run(w.t.Context())
	w.settle()
	return isCrashed
}

func TestEveryListedCrashEndsWhereTheUncrashedFlowEnds(t *testing.T) {
	t.Parallel()
	for flow, prepare := range crashFlows() {
		for _, outcome := range listedOutcomes(t, flow) {
			if point, isCrash := strings.CutPrefix(outcome, "crash:"); isCrash {
				t.Run(flow+"/"+outcome, func(t *testing.T) {
					t.Parallel()
					testCrashes(t, prepare, faultpoint.Point(point))
				})
			}
		}
	}
}

func testCrashes(t *testing.T, prepare func(w *world) func(ctx context.Context), point faultpoint.Point) {
	t.Helper()
	calm := newWorld(t)
	prepare(calm)(t.Context())
	calm.settle()
	want := calm.ending()
	for nth := 1; ; nth++ {
		w := newWorld(t)
		isCrashed := w.runWithCrash(prepare(w), point, nth)
		if got := w.ending(); got != want {
			t.Fatalf("crash %d ended in\n%+v, want\n%+v", nth, got, want)
		}
		if isCrashed {
			continue
		}
		if nth == 1 {
			t.Fatalf("the flow never reaches %s", point)
		}
		return
	}
}
