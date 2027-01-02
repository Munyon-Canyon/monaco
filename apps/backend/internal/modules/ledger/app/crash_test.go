//go:build faultpoints

package app_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func ledgerPoints() []faultpoint.Point {
	return []faultpoint.Point{
		faultpoint.AfterCreate, faultpoint.AfterSign, faultpoint.AfterBroadcast, faultpoint.AfterExecute,
		faultpoint.BeforeCommit, faultpoint.AfterSellRequest, faultpoint.AfterSellConfirm,
	}
}

type crashCase struct {
	name  string
	fates []fate
	setup func(ctx context.Context, w *world) error
	run   func(ctx context.Context, w *world) error
}

func crashCases() []crashCase {
	funded := func(ctx context.Context, w *world) error {
		return errors.Join(w.deposit(ctx, "cash", w.alice, 10_000), w.fund(ctx, "stake", w.alice, 5_000))
	}
	invested := func(ctx context.Context, w *world) error {
		return errors.Join(funded(ctx, w),
			w.trade(ctx, "buy", w.newProposal(ctx, contract.Buy, 3_000), contract.Buy, 3_000))
	}
	fund := func(ctx context.Context, w *world) error { return w.fund(ctx, "op", w.alice, 1_000) }
	unpricedFund := func(ctx context.Context, w *world) error {
		w.isPriced = false
		return fund(ctx, w)
	}
	withdraw := func(ctx context.Context, w *world) error { return w.withdraw(ctx, "op", w.alice, 1_000) }
	bounce := func(ctx context.Context, w *world) error { return w.bounce(ctx, "op", 50) }
	cashOut := func(ctx context.Context, w *world) error { return w.cashOut(ctx, "op", w.alice, 2_000) }
	withProposal := func(ctx context.Context, w *world) error {
		if err := funded(ctx, w); err != nil {
			return err
		}
		w.proposal = w.newProposal(ctx, contract.Buy, 900)
		return nil
	}
	buy := func(ctx context.Context, w *world) error { return w.trade(ctx, "op", w.proposal, contract.Buy, 900) }
	deposit := func(ctx context.Context, w *world) error { return w.deposit(ctx, "op", w.alice, 1_000) }

	return []crashCase{
		{"deposit", nil, funded, deposit},
		{"fund lands", nil, funded, fund},
		{"fund lands late", []fate{landsLate}, funded, fund},
		{"fund is rejected", []fate{isRejected}, funded, fund},
		{"fund expires", []fate{isDropped}, funded, fund},
		{"fund is refunded", nil, funded, unpricedFund},
		{"refund is rejected, then lands", []fate{lands, isRejected}, funded, unpricedFund},
		{"refund expires, then lands", []fate{lands, isDropped}, funded, unpricedFund},
		{"withdrawal lands", nil, funded, withdraw},
		{"withdrawal expires", []fate{isDropped}, funded, withdraw},
		{"bounce lands", nil, funded, bounce},
		{"bounce is rejected, then lands", []fate{isRejected}, funded, bounce},
		{"trade fills", nil, withProposal, buy},
		{"trade is rejected", []fate{isRejected}, withProposal, buy},
		{"trade expires", []fate{isDropped}, withProposal, buy},
		{"cash-out of cash", nil, funded, cashOut},
		{"cash-out with a sale", nil, invested, cashOut},
		{"cash-out with a failed sale", []fate{isRejected}, invested, cashOut},
		{"cash-out with a payout that expires", []fate{lands, isDropped}, invested, cashOut},
	}
}

func TestEveryCrashPointConvergesToTheUncrashedOutcome(t *testing.T) {
	t.Parallel()
	for _, c := range crashCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			uow := newDatabase(t)
			want := c.prepare(t, uow).finish(c)
			crashes := map[faultpoint.Point]int{}
			for _, point := range ledgerPoints() {
				for nth := 1; c.crashAt(t, uow, point, nth, want); nth++ {
					crashes[point] = nth
				}
			}
			t.Logf("crashes survived: %v", crashes)
			if crashes[faultpoint.BeforeCommit] == 0 {
				t.Error("no transaction was ever crashed")
			}
		})
	}
}

func (c crashCase) prepare(t *testing.T, uow *db.UnitOfWork) *world {
	t.Helper()
	w := newWorld(t, uow)
	must(t, c.setup(t.Context(), w))
	w.chain.fates = append([]fate{}, c.fates...)
	return w
}

func (w *world) finish(c crashCase) map[string]string {
	w.t.Helper()
	must(w.t, c.run(w.t.Context(), w))
	w.check()
	once := w.snapshot()
	must(w.t, c.run(w.t.Context(), w))
	w.requireSame(c.name+" ran twice", once, w.snapshot())
	return once
}

func (c crashCase) crashAt(
	t *testing.T, uow *db.UnitOfWork, point faultpoint.Point, nth int, want map[string]string,
) bool {
	t.Helper()
	w := c.prepare(t, uow)
	ctx, fuse := faultpoint.Arm(t.Context(), point, nth)
	err := c.run(ctx, w)
	if !fuse.IsBlown() {
		must(t, err)
		return false
	}
	requireCrash(t, err)
	w.restart()
	w.requireSame(fmt.Sprintf("%s after crash %d at %s", c.name, nth, point), want, w.finish(c))
	return true
}

func requireCrash(t *testing.T, err error) {
	t.Helper()
	if _, isCrash := errors.AsType[faultpoint.CrashError](err); !isCrash {
		t.Fatalf("the process went on after it crashed: %v", err)
	}
}

func TestRandomOperationsKeepEveryMoneyRuleThroughCrashes(t *testing.T) {
	t.Parallel()
	runRandomSequences(t, func(rng *rand.Rand) attempt {
		points := ledgerPoints()
		point, nth := points[rng.IntN(len(points))], 1+rng.IntN(4)
		return func(w *world, run func(context.Context) error) error {
			ctx, fuse := faultpoint.Arm(w.t.Context(), point, nth)
			err := run(ctx)
			if !fuse.IsBlown() {
				return err
			}
			requireCrash(w.t, err)
			w.t.Logf("crash %d at %s", nth, point)
			w.restart()
			return run(w.t.Context())
		}
	})
}
