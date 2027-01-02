package app_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	shards         = 2
	sequencesEach  = 5
	stepsEach      = 25
	openingDeposit = 50_000
)

type attempt func(w *world, run func(context.Context) error) error

func runToTheEnd(w *world, run func(context.Context) error) error { return run(w.t.Context()) }

func TestRandomOperationsKeepEveryMoneyRule(t *testing.T) {
	t.Parallel()
	runRandomSequences(t, func(*rand.Rand) attempt { return runToTheEnd })
}

func runRandomSequences(t *testing.T, attemptFor func(*rand.Rand) attempt) {
	t.Helper()
	for shard := range uint64(shards) {
		t.Run(fmt.Sprint("shard ", shard), func(t *testing.T) {
			t.Parallel()
			runRandomShard(t, shard, attemptFor)
		})
	}
}

func runRandomShard(t *testing.T, shard uint64, attemptFor func(*rand.Rand) attempt) {
	t.Helper()
	uow := db.New(testkit.DB(t))
	done, refused := map[string]int{}, 0
	for sequence := range uint64(sequencesEach) {
		seed := shard*sequencesEach + sequence
		rng := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec
		w := newWorld(t, uow)
		must(t, w.deposit(t.Context(), "opening-a", w.alice, openingDeposit))
		must(t, w.deposit(t.Context(), "opening-b", w.bob, openingDeposit))
		must(t, w.fund(t.Context(), "opening-fund", w.alice, openingDeposit/2))
		for i := range stepsEach {
			if kind, isDone := w.takeRandomStep(rng, seed, i, attemptFor(rng)); isDone {
				done[kind]++
			} else {
				refused++
			}
		}
	}
	t.Logf("%d sequences of %d steps: done %v, refused %d", sequencesEach, stepsEach, done, refused)
	if len(done) != 7 || refused == 0 {
		t.Errorf("the sequences missed an operation: done %v, refused %d", done, refused)
	}
}

func (w *world) requireNoDilution(seed uint64, step int, kind string, before potState) {
	w.t.Helper()
	after, err := w.potState(w.t.Context(), w.uow)
	must(w.t, err)
	if before.shares.IsZero() || after.shares.IsZero() {
		return
	}
	one := contract.NewAmount(1)
	wasWorth, err := contract.MulDiv(before.value, after.shares, one)
	must(w.t, err)
	isWorth, err := contract.MulDiv(after.value, before.shares, one)
	must(w.t, err)
	if isWorth.Cmp(wasWorth) < 0 {
		w.t.Fatalf("seed %d step %d: %s lowered the share price, %v then %v", seed, step, kind, before, after)
	}
}

func (w *world) randomStep(rng *rand.Rand, name string) (string, func(context.Context) error) {
	w.t.Helper()
	w.price = 1 + rng.Int64N(9)
	w.unspent = rng.Int64N(4)
	w.chain.fates = nil
	for range rng.IntN(4) {
		w.chain.fates = append(w.chain.fates, fate(rng.IntN(4)))
	}
	user := []uuid.UUID{w.alice, w.bob}[rng.IntN(2)]
	upTo := func(balance int64) int64 { return 1 + rng.Int64N(balance*3/4+3) + rng.Int64N(2)*rng.Int64N(2)*balance }
	cash := w.balance(contract.User(user), contract.Wallet, usdc)
	shares := w.balance(contract.User(user), contract.Shares, contract.SharesOf(w.pot))
	pot := contract.Cabal(w.pot)

	switch rng.IntN(10) {
	case 0:
		units := 1 + rng.Int64N(100_000)
		return "deposit", func(ctx context.Context) error { return w.deposit(ctx, name, user, units) }
	case 2:
		units := upTo(cash)
		return "withdraw", func(ctx context.Context) error { return w.withdraw(ctx, name, user, units) }
	case 3:
		units := upTo(cash)
		return "fund", func(ctx context.Context) error { return w.fund(ctx, name, user, units) }
	case 4:
		units := upTo(cash)
		return "refunded fund", func(ctx context.Context) error {
			w.isPriced = false
			defer func() { w.isPriced = true }()
			return w.fund(ctx, name, user, units)
		}
	case 5:
		units := 1 + rng.Int64N(500)
		return "bounce", func(ctx context.Context) error { return w.bounce(ctx, name, units) }
	case 6, 7:
		side, holding := contract.Buy, w.balance(pot, contract.Treasury, usdc)
		if rng.IntN(3) == 0 {
			side, holding = contract.Sell, w.balance(pot, contract.Treasury, stock)
		}
		units := upTo(holding)
		proposal := w.newProposal(w.t.Context(), side, units)
		return "trade", func(ctx context.Context) error { return w.trade(ctx, name, proposal, side, units) }
	default:
		units := upTo(shares)
		return "cashOut", func(ctx context.Context) error { return w.cashOut(ctx, name, user, units) }
	}
}

func (w *world) takeRandomStep(rng *rand.Rand, seed uint64, i int, try attempt) (string, bool) {
	w.t.Helper()
	kind, run := w.randomStep(rng, strconv.Itoa(i))
	before := w.snapshot()
	potBefore, err := w.potState(w.t.Context(), w.uow)
	must(w.t, err)

	if err := try(w, run); err != nil {
		if code := errs.CodeOf(err); code != contract.InsufficientBalance && code != errs.InvalidInput {
			w.t.Fatalf("seed %d step %d %s: %v", seed, i, kind, err)
		}
		w.requireSame(fmt.Sprintf("seed %d step %d refused %s", seed, i, kind), before, w.snapshot())
		return kind, false
	}
	w.check()
	if kind == "fund" || kind == "cashOut" {
		w.requireNoDilution(seed, i, kind, potBefore)
	}
	once := w.snapshot()
	must(w.t, run(w.t.Context()))
	w.requireSame(fmt.Sprintf("seed %d step %d ran %s twice", seed, i, kind), once, w.snapshot())
	return kind, true
}
