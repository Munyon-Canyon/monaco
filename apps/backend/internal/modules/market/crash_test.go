//go:build faultpoints

package market_test

import (
	"errors"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func requireCrash(t *testing.T, err error) {
	t.Helper()
	if _, isCrash := errors.AsType[faultpoint.CrashError](err); !isCrash {
		t.Fatalf("ended with %v, want a crash", err)
	}
}

func TestASampleAfterACrashStillPostsTheTickAndTheMove(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.sampleApple(100)
	w.now = w.now.Add(60e9)
	w.jupiter.Set("apple", 110*dollar)
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	requireCrash(t, w.sample(ctx))
	w.requireCount(2, countPoints)
	w.requireCount(1, countTicks)
	w.requireMoves()
	w.must(w.sample(t.Context()))
	w.requireCount(4, countPoints)
	w.requireCount(2, countTicks)
	w.requireMoves("2027-01-04 up 1000")
}

func TestACrashedSyncLeavesTheOldCatalogListed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.xstocks.tokens = []app.Token{token("NVDAx", "nvidia")}
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 1)
	requireCrash(t, w.sync(ctx))
	w.requireCount(2, `SELECT count(*) FROM assets WHERE issuer_tradable`)
	w.must(w.sync(t.Context()))
	w.requireCount(1, `SELECT count(*) FROM assets WHERE issuer_tradable`)
}

func TestABackfillAfterACrashFillsTheRest(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.setHistory("apple", 400)
	ctx, _ := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, 2)
	requireCrash(t, w.module.BackfillPrices(ctx, "AAPLx"))
	w.requireCount(365, countPoints)
	w.must(w.module.BackfillPrices(t.Context(), "AAPLx"))
	w.requireCount(400, countPoints)
}
