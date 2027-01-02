package app_test

import (
	"encoding/csv"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/app"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func testOutcomes(t *testing.T, flow string, produce map[string]func(w *world) string) {
	t.Helper()
	listed := listedOutcomes(t, flow)
	for outcome := range produce {
		if !slices.Contains(listed, outcome) {
			t.Errorf("flow %s does not list %s", flow, outcome)
		}
	}
	for _, outcome := range listed {
		if strings.HasPrefix(outcome, "crash:") {
			continue
		}
		t.Run(outcome, func(t *testing.T) {
			t.Parallel()
			run, isCovered := produce[outcome]
			if !isCovered {
				t.Fatalf("no test produces %s", outcome)
			}
			w := newWorld(t)
			w.seed(usdc, 10_000)
			if got := run(w); got != outcome {
				t.Fatalf("the flow ended in %q", got)
			}
			w.check()
		})
	}
}

func listedOutcomes(t *testing.T, flow string) []string {
	t.Helper()
	flows, err := os.OpenRoot("../../../../../../packages/flows/backend")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = flows.Close() }()
	file, err := flows.Open(flow + ".tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	rows := csv.NewReader(file)
	rows.Comma = '\t'
	table, err := rows.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(table[1][slices.Index(table[0], "outcomes")], ";")
}

func (w *world) blockedBuy(amount int64) string {
	w.t.Helper()
	op := w.buy(amount)
	w.requireStatus(op.ID, ledger.Blocked)
	w.settle()
	w.requireEvents("trade.blocked", "proposal.execution_blocked")
	w.requireBalance(ledger.Treasury, usdc, 10_000)
	if w.jupiter.QuoteCount() != 0 {
		w.t.Fatal("a blocked trade asked for a quote")
	}
	return string(w.code(op.ID))
}

func (w *world) failedBuy(wantEvents ...string) string {
	w.t.Helper()
	op := w.buy(3_000)
	w.settle()
	w.requireStatus(op.ID, ledger.Failed)
	w.requireEvents(wantEvents...)
	w.requireBalance(ledger.Treasury, usdc, 10_000)
	w.requireBalance(ledger.Venue, usdc, 0)
	return string(w.code(op.ID))
}

func TestFlow11ExecuteTrade(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "11", map[string]func(w *world) string{
		"ok": func(w *world) string {
			op := w.buy(3_000)
			w.requireBalance(ledger.Venue, usdc, 3_000)
			w.settle()
			w.requireStatus(op.ID, ledger.Confirmed)
			w.requireBalance(ledger.Treasury, usdc, 7_000)
			w.requireBalance(ledger.Venue, usdc, 0)
			w.requireBalance(ledger.Treasury, stock, 990)
			w.requireEvents("trade.submitted", "trade.confirmed", "proposal.executed")
			return "ok"
		},
		"AssetUntradable": func(w *world) string {
			w.market.state[stock] = market.Untradable
			return w.blockedBuy(3_000)
		},
		"AssetPaused": func(w *world) string {
			w.market.state[stock] = market.Paused
			return w.blockedBuy(3_000)
		},
		"CabalPaused": func(w *world) string {
			w.pause()
			return w.blockedBuy(3_000)
		},
		"InsufficientFunds": func(w *world) string { return w.blockedBuy(10_001) },
		"PriceMoved": func(w *world) string {
			w.chain.received = func(least *big.Int) *big.Int { return least.Sub(least, big.NewInt(1)) }
			return w.failedBuy("trade.submitted", "trade.failed")
		},
		"SwapFailed": func(w *world) string {
			w.chain.rejection = "custom program error: 0x1"
			return w.failedBuy("trade.submitted", "trade.failed")
		},
		"NoRoute": func(w *world) string {
			w.jupiter.RemoveRoutes()
			return w.failedBuy("trade.failed")
		},
		"JupiterUnavailable": func(w *world) string {
			w.jupiter.SetDown(true)
			op := w.buy(3_000)
			if err := w.poll(w.t.Context()); errs.CodeOf(err) == "" || err == nil {
				w.t.Fatal("the outage was swallowed")
			}
			w.requireStatus(op.ID, ledger.Signing)
			w.wait(10 * time.Minute)
			w.expireLeases()
			w.settle()
			w.requireStatus(op.ID, ledger.Failed)
			w.requireBalance(ledger.Treasury, usdc, 10_000)
			return string(w.code(op.ID))
		},
	})
}

func (w *world) failedSwap() uuid.UUID {
	w.t.Helper()
	w.chain.rejection = "custom program error: 0x1"
	op := w.buy(3_000)
	w.settle()
	w.requireStatus(op.ID, ledger.Failed)
	w.chain.rejection = ""
	return op.ID
}

func TestFlow12RetryTrade(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "12", map[string]func(w *world) string{
		"ok": func(w *world) string {
			failed := w.failedSwap()
			got := w.retryCode(w.ana, failed)
			retried := w.latest(w.op(failed).ProposalID)
			w.requireBalance(ledger.Venue, usdc, 3_000)
			w.settle()
			w.requireStatus(retried.ID, ledger.Confirmed)
			w.requireStatus(failed, ledger.Failed)
			w.requireBalance(ledger.Treasury, stock, 990)
			w.requireEvents("trade.submitted", "trade.failed", "trade.retry_requested", "trade.submitted",
				"trade.confirmed", "proposal.executed")
			return got
		},
		"Unauthorized": func(w *world) string {
			failed := w.failedSwap()
			w.exec(`UPDATE users SET banned_at = now() WHERE id = $1`, w.ana)
			return w.retryCode(w.ana, failed)
		},
		"SwapNotFound": func(w *world) string { return w.retryCode(w.ana, w.ana) },
		"NotCabalMember": func(w *world) string {
			eve := w.signUp("eve")
			return w.retryCode(eve, w.failedSwap())
		},
		"SwapNotRetryable": func(w *world) string {
			op := w.buy(3_000)
			w.settle()
			return w.retryCode(w.ana, op.ID)
		},
		"InsufficientFunds": func(w *world) string {
			failed := w.failedSwap()
			w.buy(8_000)
			w.settle()
			return w.retryCode(w.ana, failed)
		},
	})
}

func (w *world) resolve(swapID uuid.UUID, resolution ledger.OpStatus) string {
	w.t.Helper()
	err := w.module.ForceResolve(w.t.Context(), app.ForceResolve{
		OperatorID: w.ana, SwapID: swapID, Resolution: resolution, Reason: "checked on the explorer",
	})
	if err == nil {
		return "ok"
	}
	return string(errs.CodeOf(err))
}

func (w *world) stuckSwap() uuid.UUID {
	w.t.Helper()
	w.chain.stray = true
	op := w.buy(3_000)
	w.settle()
	w.requireStatus(op.ID, ledger.Stuck)
	w.chain.stray = false
	return op.ID
}

func TestFlow48ForceResolveSwap(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "48", map[string]func(w *world) string{
		"ok": func(w *world) string {
			swap := w.stuckSwap()
			if reasons := w.pauseReasons(); !slices.Equal(reasons, []cabal.PauseReason{cabal.PausedByStuckSwap}) {
				w.t.Fatalf("the cabal is paused for %v", reasons)
			}
			got := w.resolve(swap, ledger.Confirmed)
			w.requireStatus(swap, ledger.Confirmed)
			w.requireBalance(ledger.Treasury, gold, 5)
			w.requireBalance(ledger.Treasury, stock, 990)
			w.requireEvents("trade.submitted", "trade.confirmed", "proposal.executed", "admin.action")
			return got
		},
		"InvalidInput": func(w *world) string {
			swap := w.stuckSwap()
			got := w.resolve(swap, ledger.Failed)
			w.requireStatus(swap, ledger.Stuck)
			w.resolve(swap, ledger.Confirmed)
			return got
		},
		"SwapNotFound": func(w *world) string { return w.resolve(w.ana, ledger.Confirmed) },
		"SwapNotStuck": func(w *world) string { return w.resolve(w.buy(3_000).ID, ledger.Confirmed) },
		"RPCUnavailable": func(w *world) string {
			swap := w.stuckSwap()
			w.chain.isDown = true
			got := w.resolve(swap, ledger.Confirmed)
			w.chain.isDown = false
			w.resolve(swap, ledger.Confirmed)
			return got
		},
	})
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.seed(usdc, 10_000)
	bought := w.buy(6_000)
	w.settle()
	w.requireStatus(bought.ID, ledger.Confirmed)
	failed := w.failedSwap()
	if got := w.retryCode(w.ana, failed); got != "ok" {
		t.Fatalf("the retry replied %s", got)
	}
	w.settle()
	sale := w.propose(ledger.Sell, 1_000, 10_000)
	w.must(w.pass(t.Context(), sale))
	w.settle()
	w.requireStatus(w.latest(sale).ID, ledger.Confirmed)
	w.requireBalance(ledger.Treasury, stock, 1_980+990-1_000)
	w.requireBalance(ledger.Treasury, usdc, 10_000-6_000-3_000+2_970)
	cashOut := w.openCashOut(ledger.Selling, map[string]int64{usdc: 100, stock: 100})
	w.must(w.deliver(t.Context(), "trading.cashout_sell", treasury.CashOutStarted{CashOutID: cashOut, CabalID: w.pot}))
	w.settle()
	w.requireStatus(w.children(cashOut)[stock].ID, ledger.Confirmed)
	w.requireBalance(ledger.CashOut, usdc, 100+297)
	w.requireBalance(ledger.CashOut, stock, 0)
	w.check()
}
