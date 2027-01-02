//go:build faultpoints

package app_test

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type crashCase struct {
	points  []faultpoint.Point
	prepare func(w *world) (run func(ctx context.Context) error)
}

func (w *world) polling(start func(ctx context.Context) error) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		if err := start(ctx); err != nil {
			return err
		}
		for range 4 {
			if err := w.poll(ctx); err != nil {
				return err
			}
		}
		return nil
	}
}

func crashCases() map[string]crashCase {
	trade := func(w *world) func(ctx context.Context) error {
		proposal := w.propose(ledger.Buy, 3_000, 10_000)
		return w.polling(func(ctx context.Context) error {
			if err := w.pass(ctx, proposal); err != nil {
				return err
			}
			return faultpoint.Hit(ctx, faultpoint.AfterPublish)
		})
	}
	return map[string]crashCase{
		"flow 11": {
			points: []faultpoint.Point{
				faultpoint.AfterCreate, faultpoint.AfterSign, faultpoint.AfterBroadcast,
				faultpoint.AfterExecute, faultpoint.BeforeCommit, faultpoint.AfterPublish,
			},
			prepare: trade,
		},
		"flow 11 failing": {
			points: []faultpoint.Point{faultpoint.AfterExecute, faultpoint.BeforeCommit},
			prepare: func(w *world) func(ctx context.Context) error {
				w.chain.rejection = "no"
				return trade(w)
			},
		},
		"flow 12": {
			points: []faultpoint.Point{
				faultpoint.AfterCreate, faultpoint.AfterExecute, faultpoint.BeforeCommit,
			},
			prepare: func(w *world) func(ctx context.Context) error {
				failed := w.failedSwap()
				return w.polling(func(ctx context.Context) error {
					_, err := w.app.RetryTrade(ctx, w.ana, failed)
					return err
				})
			},
		},
		"flow 48": {
			points: []faultpoint.Point{faultpoint.BeforeCommit},
			prepare: func(w *world) func(ctx context.Context) error {
				stuck := w.stuckSwap()
				return func(ctx context.Context) error {
					return w.module.ForceResolve(ctx, app.ForceResolve{
						OperatorID: w.ana, SwapID: stuck, Resolution: ledger.Confirmed, Reason: "checked",
					})
				}
			},
		},
		"cash-out sell": {
			points: []faultpoint.Point{
				faultpoint.AfterCreate, faultpoint.AfterSign, faultpoint.AfterExecute, faultpoint.BeforeCommit,
				faultpoint.AfterSellRequest, faultpoint.AfterSellConfirm,
			},
			prepare: func(w *world) func(ctx context.Context) error {
				w.seed(stock, 1_000)
				w.openCashOut(ledger.Selling, map[string]int64{stock: 100})
				return w.polling(func(context.Context) error { return nil })
			},
		},
	}
}

func (w *world) ending() map[string]string {
	w.t.Helper()
	ending := map[string]string{
		"events": strings.Join(w.events(), ","), "sent": strconv.Itoa(w.chain.sentCount()),
	}
	balances, err := w.book.Reader.Balances(w.t.Context(), w.uow, ledger.Cabal(w.pot))
	w.must(err)
	for _, b := range balances {
		ending[string(b.Account)+" "+b.Asset] = b.Amount.String()
	}
	return ending
}

func TestEveryCrashEndsAsIfItNeverHappened(t *testing.T) {
	t.Parallel()
	for name, c := range crashCases() {
		for _, point := range c.points {
			t.Run(name+" "+string(point), func(t *testing.T) {
				t.Parallel()
				calm := fundedWorld(t)
				calm.must(c.prepare(calm)(t.Context()))
				hits := 0
				for c.recovers(t, point, hits+1, calm.ending()) {
					hits++
				}
				if hits == 0 {
					t.Fatal("the flow never reaches this point")
				}
			})
		}
	}
}

func (c crashCase) recovers(t *testing.T, point faultpoint.Point, hit int, want map[string]string) bool {
	t.Helper()
	w := fundedWorld(t)
	run := c.prepare(w)
	ctx, fuse := faultpoint.Arm(t.Context(), point, hit)
	err := run(ctx)
	if !fuse.IsBlown() {
		w.must(err)
		return false
	}
	if _, isCrash := errors.AsType[faultpoint.CrashError](err); !isCrash {
		t.Fatalf("hit %d ended with %v", hit, err)
	}
	w.restart()
	w.expireLeases()
	w.must(run(t.Context()))
	if got := w.ending(); !maps.Equal(got, want) {
		t.Fatalf("hit %d:\nwant %v\ngot  %v", hit, want, got)
	}
	w.check()
	return true
}
