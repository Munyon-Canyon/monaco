package app_test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract/ledgertest"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func requireCode(t *testing.T, err error, want errs.Code) {
	t.Helper()
	if err == nil || errs.CodeOf(err) != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}

func (w *world) openWithdrawal() contract.Op {
	w.t.Helper()
	amount := contract.NewAmount(1_000)
	op, err := w.openHeld(w.t.Context(), contract.OpenOp{
		Kind: contract.OpWithdraw, Status: contract.Created, RequestKey: w.key("w"),
		UserID: w.alice, Asset: usdc, Amount: amount, Destination: "outside",
	}, contract.WithdrawHold, shift(contract.User(w.alice), contract.Wallet, contract.HeldCash, usdc, amount)...)
	must(w.t, err)
	return op
}

func TestAReusedKeyNeverAnswersForADifferentRequest(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	first := contract.OpenOp{
		Kind: contract.OpWithdraw, Status: contract.Created, RequestKey: w.key("k"), UserID: w.alice,
		Asset: usdc, Amount: contract.NewAmount(1_000_000), Destination: "address-1",
	}
	open := func(op contract.OpenOp) (opened contract.Op, opening contract.Opening, err error) {
		err = w.uow.Do(t.Context(), func(tx *db.Tx) error {
			opened, opening, err = w.Open(t.Context(), tx, op)
			return err
		})
		return opened, opening, err
	}
	created, opening, err := open(first)
	must(t, err)
	if opening != contract.IsNew {
		t.Fatal("the first request was not new")
	}
	again, opening, err := open(first)
	must(t, err)
	if opening != contract.IsExisting || again.ID != created.ID {
		t.Fatalf("the replay opened %v", again)
	}
	for name, change := range map[string]func(*contract.OpenOp){
		"amount":      func(op *contract.OpenOp) { op.Amount = contract.NewAmount(1_000_001) },
		"asset":       func(op *contract.OpenOp) { op.Asset = stock },
		"person":      func(op *contract.OpenOp) { op.UserID = w.bob },
		"destination": func(op *contract.OpenOp) { op.Destination = "address-2" },
	} {
		other := first
		change(&other)
		if _, _, err := open(other); errs.CodeOf(err) != errs.IdempotencyKeyReused {
			t.Errorf("another %s: got %v", name, err)
		}
	}
}

func TestWithdrawalsRacingForTheSameCashNeverOverdraw(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	must(t, w.deposit(t.Context(), "cash", w.alice, 1_000))
	amount := contract.NewAmount(400)
	errsByRunner := race(8, func(i int) error {
		_, err := w.openHeld(t.Context(), contract.OpenOp{
			Kind: contract.OpWithdraw, Status: contract.Created, RequestKey: w.key(strconv.Itoa(i)),
			UserID: w.alice, Asset: usdc, Amount: amount,
		}, contract.WithdrawHold, shift(contract.User(w.alice), contract.Wallet, contract.HeldCash, usdc, amount)...)
		return err
	})
	accepted := 0
	for _, err := range errsByRunner {
		if err == nil {
			accepted++
			continue
		}
		requireCode(t, err, contract.InsufficientBalance)
	}
	if accepted != 2 || w.balance(contract.User(w.alice), contract.Wallet, usdc) != 200 {
		t.Fatalf("accepted %d withdrawals of 400 from 1000", accepted)
	}
	w.check()
}

func race(runners int, run func(i int) error) []error {
	results := make([]error, runners)
	var group sync.WaitGroup
	for i := range runners {
		group.Go(func() { results[i] = run(i) })
	}
	group.Wait()
	return results
}

func TestWorkersRacingOnOneRequestPayOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	must(t, w.deposit(t.Context(), "cash", w.alice, 5_000))
	w.isClockHeld = true
	for _, err := range race(8, func(int) error { return w.withdraw(t.Context(), "once", w.alice, 1_000) }) {
		if code := errs.CodeOf(err); err != nil && code != contract.LeaseLost {
			t.Error(err)
		}
	}
	w.isClockHeld = false
	must(t, w.withdraw(t.Context(), "once", w.alice, 1_000))
	if w.chain.landedCount() != 1 {
		t.Fatalf("%d transfers landed", w.chain.landedCount())
	}
	if cash := w.balance(contract.User(w.alice), contract.Wallet, usdc); cash != 4_000 {
		t.Fatalf("alice has %d", cash)
	}
	w.check()
}

func TestALiveLeaseKeepsOtherSignersOutAndAStolenOneCannotSave(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	op := w.openWithdrawal()
	lease := func(from contract.OpStatus) (token uuid.UUID, isLeased bool) {
		must(t, w.uow.Do(ctx, func(tx *db.Tx) (err error) {
			token, isLeased, err = w.Lease(ctx, tx, op.ID, from)
			return err
		}))
		return token, isLeased
	}
	save := func(token uuid.UUID, signature string) error {
		return w.uow.Do(ctx, func(tx *db.Tx) error {
			_, err := w.SaveSigned(ctx, tx, op.ID, token, contract.SignedTx{
				Bytes: []byte{1}, Signature: signature, LastValidBlockHeight: 9,
			})
			return err
		})
	}
	slow, isLeased := lease(contract.Created)
	if !isLeased {
		t.Fatal("the first signer got no lease")
	}
	if _, isLeased := lease(contract.Signing); isLeased {
		t.Fatal("a second signer leased a live op")
	}
	_, err := w.uow.Exec(ctx, "UPDATE money_ops SET lease_until = now() - interval '1 second' WHERE id = $1", op.ID)
	must(t, err)
	fast, isLeased := lease(contract.Signing)
	if !isLeased {
		t.Fatal("a lapsed lease was not taken over")
	}
	requireCode(t, save(slow, "slow"), contract.LeaseLost)
	must(t, save(fast, "fast"))
	requireCode(t, save(fast, "again"), contract.LeaseLost)
	attempts, err := w.ChainTxs(ctx, w.uow, op.ID)
	must(t, err)
	if len(attempts) != 1 || attempts[0].Signature != "fast" {
		t.Fatalf("attempts: %v", attempts)
	}
}

func TestPostRefusesWhatWouldBreakTheBook(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	op := w.openWithdrawal()
	alice, one := contract.User(w.alice), contract.NewAmount(1)
	post := func(kind contract.TxnKind, entries []contract.Entry, locks ...func(*db.Tx) error) error {
		return w.uow.Do(ctx, func(tx *db.Tx) error {
			for _, lock := range locks {
				if err := lock(tx); err != nil {
					return err
				}
			}
			return w.post(ctx, tx, op, kind, entries...)
		})
	}
	lockAlice := func(tx *db.Tx) error { return w.LockUser(ctx, tx, w.alice) }
	lockPot := func(tx *db.Tx) error { return w.LockCabal(ctx, tx, w.pot) }
	hold := shift(alice, contract.Wallet, contract.HeldCash, usdc, one)
	land := shift(alice, contract.HeldCash, contract.External, usdc, one)
	toPot := []contract.Entry{
		entry(alice, contract.HeldCash, usdc, one.Neg()), entry(contract.Cabal(w.pot), contract.Treasury, usdc, one),
	}

	requireCode(t, post(contract.WithdrawLand, land), contract.LockNotHeld)
	requireCode(t, post(contract.WithdrawHold, hold, lockAlice), contract.AlreadyPosted)
	requireCode(t, post(contract.WithdrawLand, land[:1], lockAlice), contract.InvalidPosting)
	requireCode(t, post(contract.WithdrawLand, toPot, lockPot, lockAlice), contract.InvalidPosting)
	if err := post(contract.FundMint, land, lockAlice); err == nil {
		t.Error("a withdrawal posted a fund mint")
	}
	w.check()
}

func TestStatusesFollowTheLifecycleOfTheirKind(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	op := w.openWithdrawal()
	try := func(from, to contract.OpStatus) (isMoved bool, err error) {
		err = w.uow.Do(ctx, func(tx *db.Tx) error {
			isMoved, err = w.Move(ctx, tx, op.ID, from, to, map[string]string{"code": "PrivyUnavailable"})
			return err
		})
		return isMoved, err
	}
	_, err := try(contract.Created, contract.Submitted)
	requireCode(t, err, contract.IllegalMove)
	isMoved, err := try(contract.Created, contract.Failed)
	must(t, err)
	isMovedAgain, err := try(contract.Created, contract.Failed)
	must(t, err)
	if !isMoved || isMovedAgain {
		t.Fatalf("first move %v, second move %v", isMoved, isMovedAgain)
	}
	requireCode(t, w.uow.Do(ctx, func(tx *db.Tx) error {
		_, err := w.Retry(ctx, tx, op.ID)
		return err
	}), contract.IllegalMove)

	failed, err := w.List(ctx, w.uow, contract.OpPage{
		Kind: contract.OpWithdraw, Statuses: []contract.OpStatus{contract.Failed}, Limit: 10,
	})
	must(t, err)
	if len(failed) != 1 || failed[0].Destination != "outside" {
		t.Fatalf("failed withdrawals: %+v", failed)
	}
}

func TestASlowTransferIsNotReplacedBeforeItsExpiryIsProven(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	w.chain.fates = []fate{isDropped}
	op := w.openWithdrawal()
	flow := transfer{
		world: w,
		moves: func(contract.Op) []contract.Delta { return nil },
		landed: func(context.Context, *db.Tx, contract.Op, contract.Landing) error {
			return errs.New(errs.Internal, "it never landed")
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	}
	must(t, w.cycle.Send(ctx, op.ID, flow))
	status := func() contract.OpStatus {
		must(t, w.cycle.Confirm(ctx, op.ID, flow))
		op, err := w.Op(ctx, w.uow, op.ID)
		must(t, err)
		return op.Status
	}
	w.chain.advance(150)
	for range 2 {
		w.wait(time.Hour)
		if got := status(); got != contract.Submitted {
			t.Fatalf("%s at the last valid height", got)
		}
	}
	w.chain.advance(1)
	if got := status(); got != contract.Submitted {
		t.Fatalf("%s on the first miss", got)
	}
	w.wait(29 * time.Second)
	if got := status(); got != contract.Submitted {
		t.Fatalf("%s 29 s after the first miss", got)
	}
	w.wait(time.Second)
	if got := status(); got != contract.Failed {
		t.Fatalf("%s 30 s after the first miss", got)
	}
	for i, slot := range w.chain.minSlots {
		if slot <= 1000 {
			t.Errorf("status read %d did not carry the slot of the height read: %d", i, slot)
		}
	}
}

func TestAnUnreachableChainNeverEndsATransfer(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	w.chain.outage = errs.New(errs.Unavailable, "rpc down")
	requireCode(t, w.withdraw(ctx, "w", w.alice, 1_000), errs.Unavailable)
	w.chain.advance(500)
	for range 3 {
		w.wait(time.Hour)
		requireCode(t, w.withdraw(ctx, "w", w.alice, 1_000), errs.Unavailable)
	}
	if held := w.balance(contract.User(w.alice), contract.HeldCash, usdc); held != 1_000 {
		t.Fatalf("an unread transfer released its hold, %d held", held)
	}
	w.chain.outage = nil
	must(t, w.withdraw(ctx, "w", w.alice, 1_000))
	if cash := w.balance(contract.User(w.alice), contract.Wallet, usdc); cash != 5_000 {
		t.Fatalf("alice has %d after a transfer that never left", cash)
	}
	w.check()
}

func TestARejectionWithNoReasonStillReleasesTheMoney(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	must(t, w.deposit(t.Context(), "cash", w.alice, 5_000))
	w.chain.fates = []fate{isRejected}
	must(t, w.withdraw(t.Context(), "w", w.alice, 1_000))
	if cash := w.balance(contract.User(w.alice), contract.Wallet, usdc); cash != 5_000 {
		t.Fatalf("alice has %d", cash)
	}
}

func TestAnOpWithALiveTransactionCannotBeEndedOrForgotten(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	op := w.openWithdrawal()
	forgetful := transfer{
		world:  w,
		moves:  func(contract.Op) []contract.Delta { return nil },
		landed: func(context.Context, *db.Tx, contract.Op, contract.Landing) error { return nil },
	}
	must(t, w.cycle.Send(ctx, op.ID, forgetful))
	must(t, w.uow.Do(ctx, func(tx *db.Tx) error {
		isMoved, err := w.Move(ctx, tx, op.ID, contract.Submitted, contract.Failed, nil)
		if isMoved {
			t.Error("an op failed while its transaction could still land")
		}
		return err
	}))
	requireCode(t, w.cycle.Confirm(ctx, op.ID, forgetful), contract.IllegalMove)
	attempts, err := w.ChainTxs(ctx, w.uow, op.ID)
	must(t, err)
	if attempts[0].Status != contract.ChainSent {
		t.Fatalf("the landing was recorded as %s with no posting", attempts[0].Status)
	}
}

func TestFindersAnswerWhatTheMoneyModulesAsk(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	must(t, w.fund(ctx, "fund", w.alice, 4_000))
	proposal := w.newProposal(ctx, contract.Buy, 900)
	if _, isFound, err := w.LatestSwapOf(ctx, w.uow, proposal); isFound || err != nil {
		t.Fatalf("a swap before the trade: %v, %v", isFound, err)
	}
	w.chain.outage = errs.New(errs.Unavailable, "rpc down")
	requireCode(t, w.trade(ctx, "buy", proposal, contract.Buy, 900), errs.Unavailable)
	requireLive := func(want bool) {
		t.Helper()
		isLive, err := w.HasLiveTrade(ctx, w.uow, w.pot)
		must(t, err)
		if isLive != want {
			t.Fatalf("live trade: %v", isLive)
		}
	}
	requireLive(true)
	requireCode(t, w.trade(ctx, "second", w.newProposal(ctx, contract.Buy, 5), contract.Buy, 5), contract.LiveOpExists)
	w.chain.outage = nil
	must(t, w.trade(ctx, "buy", proposal, contract.Buy, 900))
	requireLive(false)

	swap, isFound, err := w.LatestSwapOf(ctx, w.uow, proposal)
	must(t, err)
	if !isFound || swap.RequestKey != w.key("buy") {
		t.Fatalf("latest swap: %v %+v", isFound, swap)
	}
	attempts, err := w.ChainTxs(ctx, w.uow, swap.ID)
	must(t, err)
	found, isFound, err := w.ChainTxBySignature(ctx, w.uow, attempts[0].Signature)
	must(t, err)
	if !isFound || found.OpID != swap.ID || found.Kind != contract.ChainSwap || len(found.Landing.Deltas) != 2 {
		t.Fatalf("by signature: %v %+v", isFound, found)
	}
	if _, isFound, err := w.ChainTxBySignature(ctx, w.uow, "stranger"); isFound || err != nil {
		t.Fatalf("a stranger's signature: %v, %v", isFound, err)
	}

	must(t, w.uow.Do(ctx, func(tx *db.Tx) error {
		_, _, err := w.Open(ctx, tx, contract.OpenOp{
			Kind: contract.OpOnramp, Status: contract.Created, RequestKey: w.key("card"), UserID: w.alice, Asset: usdc,
			Detail: map[string]string{"link_token_hash": "abc"},
		})
		return err
	}))
	onramp, isFound, err := w.OnrampByLinkToken(ctx, w.uow, "abc")
	must(t, err)
	if !isFound || onramp.RequestKey != w.key("card") {
		t.Fatalf("onramp: %v %+v", isFound, onramp)
	}
}

func TestAWalletHasOneLiveTopUp(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	ctx := t.Context()
	save := func(signature string) (id uuid.UUID, err error) {
		err = w.uow.Do(ctx, func(tx *db.Tx) error {
			id, err = w.SaveSignedTopUp(ctx, tx, "wallet", contract.SignedTx{
				Bytes: []byte{1}, Signature: signature, LastValidBlockHeight: 9,
			})
			return err
		})
		return id, err
	}
	first, err := save("one")
	must(t, err)
	_, err = save("two")
	requireCode(t, err, contract.LiveTopUpExists)
	live, err := w.LiveTopUps(ctx, w.uow)
	must(t, err)
	if len(live) != 1 || live[0].ID != first || live[0].Destination != "wallet" {
		t.Fatalf("live top-ups: %+v", live)
	}
	must(t, w.uow.Do(ctx, func(tx *db.Tx) error {
		_, err := w.MarkChain(ctx, tx, first, contract.ChainSigned, contract.ChainResult{Status: contract.ChainLanded})
		return err
	}))
	_, err = save("three")
	must(t, err)
	count, err := w.CountTopUps(ctx, w.uow, "wallet", time.Unix(0, 0))
	must(t, err)
	if count != 2 {
		t.Fatalf("%d top-ups", count)
	}
}

func TestProblemsFindsEveryKindOfDamage(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.FreshDB(t)))
	ctx := t.Context()
	must(t, w.deposit(ctx, "cash", w.alice, 5_000))
	must(t, w.fund(ctx, "fund", w.alice, 1_000))
	w.check()
	for want, damage := range map[string]string{
		"unbalanced": "UPDATE ledger_entries SET amount = amount + 1 WHERE account = 'treasury'",
		"shares":     "UPDATE balances SET amount = amount + 1 WHERE account = 'shares'",
		"overdrawn":  "UPDATE balances SET amount = -1 WHERE account = 'wallet'",
		"ended":      "UPDATE chain_txs SET status = 'sent', landed_slot = NULL, deltas = NULL",
		"attempts": `INSERT INTO chain_txs (op_id, kind, signed_tx, signature, last_valid_block_height)
			SELECT op_id, kind, signed_tx, 'copy', 1 FROM chain_txs`,
	} {
		rolledBack := errs.New(errs.Conflict, "undo the damage")
		err := w.uow.Do(ctx, func(tx *db.Tx) error {
			for _, sql := range []string{
				"ALTER TABLE ledger_entries DISABLE TRIGGER USER", "DROP INDEX chain_txs_live_op_key",
				"ALTER TABLE balances DROP CONSTRAINT balances_no_overdraft", damage,
			} {
				if _, err := tx.Exec(ctx, sql); err != nil {
					return err
				}
			}
			problems, err := ledgertest.Problems(ctx, tx)
			if !strings.Contains(strings.Join(problems, " "), want+":") {
				t.Errorf("%s damage went unseen: %v, %v", want, problems, err)
			}
			return rolledBack
		})
		requireCode(t, err, errs.Conflict)
	}
}

func TestProblemsFindsADriftedBalance(t *testing.T) {
	t.Parallel()
	w := newWorld(t, db.New(testkit.DB(t)))
	must(t, w.deposit(t.Context(), "cash", w.alice, 5_000))
	_, err := w.uow.Exec(t.Context(), "UPDATE balances SET amount = amount + 1 WHERE account = 'wallet'")
	must(t, err)
	problems, err := ledgertest.Problems(t.Context(), w.uow)
	must(t, err)
	if len(problems) != 1 {
		t.Fatalf("problems: %v", problems)
	}
}
