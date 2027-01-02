package app_test

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func notQuiet() error { return errs.New(errs.Internal, "the op never came to rest") }

type transfer struct {
	*world
	moves  func(op contract.Op) []contract.Delta
	landed func(ctx context.Context, tx *db.Tx, op contract.Op, landing contract.Landing) error
	failed func(ctx context.Context, tx *db.Tx, op contract.Op) error
}

func (f transfer) Sign(_ context.Context, op contract.Op) (contract.SignedTx, error) {
	signed, err := f.chain.sign(f.moves(op)...)
	signed.Signature = f.name + signed.Signature
	return signed, err
}

func (f transfer) Submitted(ctx context.Context, tx *db.Tx, op contract.Op, _ string) error {
	return emit(ctx, tx, op, "submitted")
}

func (f transfer) Landed(ctx context.Context, tx *db.Tx, op contract.Op, landing contract.Landing) error {
	if err := f.landed(ctx, tx, op, landing); err != nil {
		return err
	}
	return emit(ctx, tx, op, "landed")
}

func (f transfer) Failed(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.ChainResult) error {
	if err := f.failed(ctx, tx, op); err != nil {
		return err
	}
	return emit(ctx, tx, op, "failed")
}

func (w *world) drive(ctx context.Context, opID uuid.UUID, flow contract.Flow) (contract.Op, error) {
	for range 12 {
		if err := w.cycle.Send(ctx, opID, flow); err != nil {
			return contract.Op{}, err
		}
		if err := w.cycle.Confirm(ctx, opID, flow); err != nil {
			return contract.Op{}, err
		}
		op, err := w.Op(ctx, w.uow, opID)
		if err != nil {
			return contract.Op{}, err
		}
		if op.Status != contract.Submitted && !domain.CanSign(op.Kind, op.Status) {
			return op, nil
		}
		if w.isClockHeld {
			continue
		}
		w.chain.advance(100)
		w.wait(31 * time.Second)
		if _, err := w.uow.Exec(
			ctx,
			"UPDATE money_ops SET lease_until = now() - interval '1 second' WHERE id = $1 AND lease_until IS NOT NULL",
			opID,
		); err != nil {
			return contract.Op{}, err
		}
	}
	if w.isClockHeld {
		return contract.Op{}, nil
	}
	return contract.Op{}, notQuiet()
}

func move(owner uuid.UUID, mint string, amount contract.Amount) contract.Delta {
	return contract.Delta{Address: owner.String(), Mint: mint, Amount: amount}
}

func entry(owner contract.Owner, account contract.Account, asset string, amount contract.Amount) contract.Entry {
	return contract.Entry{Owner: owner, Account: account, Asset: asset, Amount: amount}
}

func shift(owner contract.Owner, from, to contract.Account, asset string, amount contract.Amount) []contract.Entry {
	return []contract.Entry{entry(owner, from, asset, amount.Neg()), entry(owner, to, asset, amount)}
}

func (w *world) post(ctx context.Context, tx *db.Tx, op contract.Op, kind contract.TxnKind, e ...contract.Entry) error {
	return w.Post(ctx, tx, contract.Txn{OpID: op.ID, Kind: kind, Entries: e})
}

func (w *world) step(ctx context.Context, tx *db.Tx, op contract.Op, from, to contract.OpStatus) error {
	isMoved, err := w.Move(ctx, tx, op.ID, from, to, nil)
	if err == nil && !isMoved {
		return fmt.Errorf("%s was not %s", op.Kind, from)
	}
	return err
}

func (w *world) lockBoth(ctx context.Context, tx *db.Tx, user uuid.UUID) error {
	if err := w.LockCabal(ctx, tx, w.pot); err != nil {
		return err
	}
	return w.LockUser(ctx, tx, user)
}

func (w *world) deposit(ctx context.Context, name string, user uuid.UUID, units int64) error {
	amount := contract.NewAmount(units)
	if !w.deposited[name] {
		w.deposited[name] = true
		w.chain.credit(move(user, usdc, amount))
	}
	return w.uow.Do(ctx, func(tx *db.Tx) error {
		if err := w.LockUser(ctx, tx, user); err != nil {
			return err
		}
		op, opening, err := w.Open(ctx, tx, contract.OpenOp{
			Kind: contract.OpDeposit, Status: contract.Credited, RequestKey: w.key(name),
			UserID: user, Asset: usdc, Amount: amount,
		})
		if err != nil || opening == contract.IsExisting {
			return err
		}
		if err := w.post(ctx, tx, op, contract.DepositTxn,
			shift(contract.User(user), contract.External, contract.Wallet, usdc, amount)...); err != nil {
			return err
		}
		return emit(ctx, tx, op, "credited")
	})
}

func (w *world) openHeld(
	ctx context.Context, want contract.OpenOp, kind contract.TxnKind, entries ...contract.Entry,
) (op contract.Op, err error) {
	err = w.uow.Do(ctx, func(tx *db.Tx) error {
		if want.CabalID != uuid.Nil {
			if err := w.LockCabal(ctx, tx, want.CabalID); err != nil {
				return err
			}
		}
		if want.UserID != uuid.Nil {
			if err := w.LockUser(ctx, tx, want.UserID); err != nil {
				return err
			}
		}
		var opening contract.Opening
		op, opening, err = w.Open(ctx, tx, want)
		if err != nil || opening == contract.IsExisting {
			return err
		}
		return w.post(ctx, tx, op, kind, entries...)
	})
	return op, err
}

func (w *world) withdraw(ctx context.Context, name string, user uuid.UUID, units int64) error {
	amount, owner := contract.NewAmount(units), contract.User(user)
	op, err := w.openHeld(ctx, contract.OpenOp{
		Kind: contract.OpWithdraw, Status: contract.Created, RequestKey: w.key(name),
		UserID: user, Asset: usdc, Amount: amount, Destination: "outside",
	}, contract.WithdrawHold, shift(owner, contract.Wallet, contract.HeldCash, usdc, amount)...)
	if err != nil {
		return err
	}
	_, err = w.drive(ctx, op.ID, transfer{
		world: w,
		moves: func(contract.Op) []contract.Delta { return []contract.Delta{move(user, usdc, amount.Neg())} },
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.Landing) error {
			if err := w.post(ctx, tx, op, contract.WithdrawLand,
				shift(owner, contract.HeldCash, contract.External, usdc, amount)...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Confirmed)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			if err := w.post(ctx, tx, op, contract.WithdrawRelease,
				shift(owner, contract.HeldCash, contract.Wallet, usdc, amount)...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	})
	return err
}

func (w *world) fund(ctx context.Context, name string, user uuid.UUID, units int64) error {
	amount, owner, pot := contract.NewAmount(units), contract.User(user), contract.Cabal(w.pot)
	op, err := w.openHeld(ctx, contract.OpenOp{
		Kind: contract.OpFund, Status: contract.Created, RequestKey: w.key(name),
		UserID: user, CabalID: w.pot, Asset: usdc, Amount: amount,
	}, contract.FundHold, shift(owner, contract.Wallet, contract.HeldCash, usdc, amount)...)
	if err != nil {
		return err
	}
	op, err = w.drive(ctx, op.ID, transfer{
		world: w,
		moves: func(contract.Op) []contract.Delta {
			return []contract.Delta{move(user, usdc, amount.Neg()), move(w.pot, usdc, amount)}
		},
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.Landing) error {
			if err := w.post(ctx, tx, op, contract.FundLand, entry(owner, contract.HeldCash, usdc, amount.Neg()),
				entry(pot, contract.Inbound, usdc, amount)); err != nil {
				return err
			}
			if err := w.step(ctx, tx, op, contract.Submitted, contract.Landed); err != nil {
				return err
			}
			return w.mint(ctx, tx, op)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			if err := w.post(ctx, tx, op, contract.FundRelease,
				shift(owner, contract.HeldCash, contract.Wallet, usdc, amount)...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	})
	if err != nil || (op.Status != contract.Landed && op.Status != contract.Refunding) {
		return err
	}
	return w.refund(ctx, op)
}

func (w *world) mint(ctx context.Context, tx *db.Tx, fund contract.Op) error {
	if !w.isPriced {
		return nil
	}
	pot, err := w.potState(ctx, tx)
	if err != nil {
		return err
	}
	shares, err := contract.MintShares(fund.Amount, pot.shares, pot.value)
	if errs.CodeOf(err) == contract.PotValueZero || (err == nil && shares.IsZero()) {
		return nil
	}
	if err != nil {
		return err
	}
	owner, asset := contract.Cabal(w.pot), contract.SharesOf(w.pot)
	entries := shift(owner, contract.Inbound, contract.Treasury, usdc, fund.Amount)
	entries = append(entries, entry(owner, contract.Issued, asset, shares.Neg()),
		entry(contract.User(fund.UserID), contract.Shares, asset, shares))
	if err := w.post(ctx, tx, fund, contract.FundMint, entries...); err != nil {
		return err
	}
	return w.step(ctx, tx, fund, contract.Landed, contract.Settled)
}

func (w *world) openRefund(ctx context.Context, fund contract.Op) (refund contract.Op, err error) {
	err = w.uow.Do(ctx, func(tx *db.Tx) error {
		if err := w.lockBoth(ctx, tx, fund.UserID); err != nil {
			return err
		}
		refund, _, err = w.Open(ctx, tx, contract.OpenOp{
			Kind: contract.OpRefund, Status: contract.Signing, RequestKey: fund.RequestKey + ":refund",
			ParentID: fund.ID, UserID: fund.UserID, CabalID: fund.CabalID, Asset: usdc, Amount: fund.Amount,
		})
		if err != nil {
			return err
		}
		if _, err := w.Retry(ctx, tx, refund.ID); err != nil {
			return err
		}
		_, err := w.Move(ctx, tx, fund.ID, contract.Landed, contract.Refunding, nil)
		return err
	})
	return refund, err
}

func (w *world) refund(ctx context.Context, fund contract.Op) error {
	refund, err := w.openRefund(ctx, fund)
	if err != nil {
		return err
	}
	pot, owner := contract.Cabal(w.pot), contract.User(fund.UserID)
	refund, err = w.drive(ctx, refund.ID, transfer{
		world: w,
		moves: func(contract.Op) []contract.Delta {
			return []contract.Delta{move(w.pot, usdc, fund.Amount.Neg()), move(fund.UserID, usdc, fund.Amount)}
		},
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.Landing) error {
			if err := w.post(ctx, tx, op, contract.RefundLand, entry(pot, contract.Inbound, usdc, fund.Amount.Neg()),
				entry(owner, contract.Wallet, usdc, fund.Amount)); err != nil {
				return err
			}
			if err := w.step(ctx, tx, fund, contract.Refunding, contract.Refunded); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Settled)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			if err := w.step(ctx, tx, fund, contract.Refunding, contract.Landed); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	})
	if err == nil && refund.Status == contract.Failed {
		return w.refund(ctx, fund)
	}
	return err
}

func (w *world) bounce(ctx context.Context, name string, units int64) error {
	amount, pot := contract.NewAmount(units), contract.Cabal(w.pot)
	if !w.deposited[name] {
		w.deposited[name] = true
		w.chain.credit(move(w.pot, usdc, amount))
	}
	op, err := w.openHeld(ctx, contract.OpenOp{
		Kind: contract.OpBounce, Status: contract.Detected, RequestKey: w.key(name),
		CabalID: w.pot, Asset: usdc, Amount: amount, Destination: "sender",
	}, contract.BounceDetect, shift(pot, contract.External, contract.Quarantine, usdc, amount)...)
	if err != nil {
		return err
	}
	for range 4 {
		op, err = w.drive(ctx, op.ID, transfer{
			world: w,
			moves: func(contract.Op) []contract.Delta { return []contract.Delta{move(w.pot, usdc, amount.Neg())} },
			landed: func(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.Landing) error {
				if err := w.post(ctx, tx, op, contract.BounceLand,
					shift(pot, contract.Quarantine, contract.External, usdc, amount)...); err != nil {
					return err
				}
				return w.step(ctx, tx, op, contract.Submitted, contract.Bounced)
			},
			failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
				return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
			},
		})
		if err != nil || op.Status == contract.Bounced {
			return err
		}
		if err := w.uow.Do(ctx, func(tx *db.Tx) error {
			_, err := w.Retry(ctx, tx, op.ID)
			return err
		}); err != nil {
			return err
		}
	}
	return notQuiet()
}

func (w *world) swapMoves(op contract.Op) []contract.Delta {
	if op.Side == contract.Buy {
		spent := op.Amount.Sub(contract.NewAmount(min(w.unspent, op.Amount.Big().Int64()-1)))
		got, err := contract.MulDiv(spent, contract.NewAmount(1), contract.NewAmount(w.price))
		if err != nil {
			w.t.Fatal(err)
		}
		return []contract.Delta{move(w.pot, usdc, spent.Neg()), move(w.pot, stock, got.Add(contract.NewAmount(1)))}
	}
	return []contract.Delta{move(w.pot, stock, op.Units.Neg()), move(w.pot, usdc, w.worth(op.Units))}
}

func (w *world) trade(ctx context.Context, name string, proposal uuid.UUID, side contract.Side, units int64) error {
	reserve, pot := contract.NewAmount(units), contract.Cabal(w.pot)
	want := contract.OpenOp{
		Kind: contract.OpSwap, Status: contract.Created, RequestKey: w.key(name),
		CabalID: w.pot, ProposalID: proposal, Side: side, Asset: stock,
	}
	input := stock
	if side == contract.Buy {
		input, want.Amount = usdc, reserve
	} else {
		want.Units = reserve
	}
	op, err := w.openHeld(ctx, want, contract.SwapReserve,
		shift(pot, contract.Treasury, contract.Venue, input, reserve)...)
	if err != nil {
		return err
	}
	_, err = w.drive(ctx, op.ID, transfer{
		world: w, moves: w.swapMoves,
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, landing contract.Landing) error {
			spent, received := landing.Deltas[0].Amount.Neg(), landing.Deltas[1]
			entries := []contract.Entry{
				entry(pot, contract.Venue, input, reserve.Neg()),
				entry(pot, contract.External, input, spent),
				entry(pot, contract.External, received.Mint, received.Amount.Neg()),
				entry(pot, contract.Treasury, received.Mint, received.Amount),
			}
			if left := reserve.Sub(spent); !left.IsZero() {
				entries = append(entries, entry(pot, contract.Treasury, input, left))
			}
			if err := w.post(ctx, tx, op, contract.SwapFill, entries...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Confirmed)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			if err := w.post(ctx, tx, op, contract.SwapRelease,
				shift(pot, contract.Venue, contract.Treasury, input, reserve)...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	})
	return err
}

func (w *world) cashOut(ctx context.Context, name string, user uuid.UUID, shares int64) error {
	op, err := w.startCashOut(ctx, name, user, contract.NewAmount(shares))
	if err != nil {
		return err
	}
	if op.Status == contract.Selling {
		if err := w.sellSlice(ctx, op); err != nil {
			return err
		}
	}
	return w.payOut(ctx, op)
}

func (w *world) startCashOut(
	ctx context.Context, name string, user uuid.UUID, shares contract.Amount,
) (op contract.Op, err error) {
	err = w.uow.Do(ctx, func(tx *db.Tx) error {
		if err := w.lockBoth(ctx, tx, user); err != nil {
			return err
		}
		var opening contract.Opening
		op, opening, err = w.Open(ctx, tx, contract.OpenOp{
			Kind: contract.OpCashOut, Status: contract.Queued, RequestKey: w.key(name),
			UserID: user, CabalID: w.pot, Asset: contract.SharesOf(w.pot), Units: shares,
		})
		if err != nil || opening == contract.IsExisting {
			return err
		}
		before, err := w.potState(ctx, tx)
		if err != nil {
			return err
		}
		entries, next, err := w.slice(before, user, shares)
		if err != nil {
			return err
		}
		if err := w.post(ctx, tx, op, contract.CashOutStart, entries...); err != nil {
			return err
		}
		if err := w.step(ctx, tx, op, contract.Queued, next); err != nil {
			return err
		}
		op, err = w.Op(ctx, tx, op.ID)
		return err
	})
	return op, err
}

func (w *world) openSale(ctx context.Context, cashOut contract.Op) (sale contract.Op, err error) {
	err = w.uow.Do(ctx, func(tx *db.Tx) error {
		if err := w.LockCabal(ctx, tx, w.pot); err != nil {
			return err
		}
		sales, err := w.Children(ctx, tx, cashOut.ID)
		if err != nil {
			return err
		}
		if len(sales) > 0 {
			sale = sales[0]
			return nil
		}
		units, err := w.OpBalance(ctx, tx, cashOut.ID, contract.CashOut, stock)
		if err != nil {
			return err
		}
		sale, _, err = w.Open(ctx, tx, contract.OpenOp{
			Kind: contract.OpSwap, Status: contract.Created, RequestKey: cashOut.RequestKey + ":sell",
			ParentID: cashOut.ID, CabalID: w.pot, Side: contract.Sell, Asset: stock, Units: units,
		})
		return err
	})
	return sale, err
}

func (w *world) sellSlice(ctx context.Context, cashOut contract.Op) error {
	pot := contract.Cabal(w.pot)
	sale, err := w.openSale(ctx, cashOut)
	if err != nil {
		return err
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterSellRequest); err != nil {
		return err
	}
	sale, err = w.drive(ctx, sale.ID, transfer{
		world: w, moves: w.swapMoves,
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, landing contract.Landing) error {
			raised := landing.Deltas[1].Amount
			entries := shift(pot, contract.CashOut, contract.External, stock, op.Units)
			entries = append(entries, shift(pot, contract.External, contract.CashOut, usdc, raised)...)
			if err := w.post(ctx, tx, op, contract.CashOutSell, entries...); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Confirmed)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			return w.step(ctx, tx, op, contract.Submitted, contract.Failed)
		},
	})
	if err != nil {
		return err
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterSellConfirm); err != nil {
		return err
	}
	return w.uow.Do(ctx, func(tx *db.Tx) error {
		if err := w.lockBoth(ctx, tx, cashOut.UserID); err != nil {
			return err
		}
		if err := w.returnUnsold(ctx, tx, cashOut, sale); err != nil {
			return err
		}
		_, err := w.Move(ctx, tx, cashOut.ID, contract.Selling, contract.Paying, nil)
		return err
	})
}

func (w *world) returnUnsold(ctx context.Context, tx *db.Tx, cashOut, sale contract.Op) error {
	unsold, err := w.OpBalance(ctx, tx, cashOut.ID, contract.CashOut, stock)
	if err != nil || unsold.IsZero() {
		return err
	}
	pot, err := w.potState(ctx, tx)
	if err != nil {
		return err
	}
	shares, err := contract.MintShares(w.worth(unsold), pot.shares, pot.value)
	if err != nil {
		return err
	}
	owner, asset := contract.Cabal(w.pot), contract.SharesOf(w.pot)
	entries := shift(owner, contract.CashOut, contract.Treasury, stock, unsold)
	if !shares.IsZero() {
		entries = append(entries, entry(owner, contract.Issued, asset, shares.Neg()),
			entry(contract.User(cashOut.UserID), contract.Shares, asset, shares))
	}
	return w.post(ctx, tx, sale, contract.CashOutReturn, entries...)
}

func (w *world) payOut(ctx context.Context, op contract.Op) error {
	payout, err := w.OpBalance(ctx, w.uow, op.ID, contract.CashOut, usdc)
	if err != nil {
		return err
	}
	if payout.IsZero() {
		return w.uow.Do(ctx, func(tx *db.Tx) error {
			_, err := w.Move(ctx, tx, op.ID, contract.Paying, contract.Failed, nil)
			return err
		})
	}
	_, err = w.drive(ctx, op.ID, transfer{
		world: w,
		moves: func(contract.Op) []contract.Delta {
			return []contract.Delta{move(w.pot, usdc, payout.Neg()), move(op.UserID, usdc, payout)}
		},
		landed: func(ctx context.Context, tx *db.Tx, op contract.Op, _ contract.Landing) error {
			if err := w.post(ctx, tx, op, contract.CashOutPay,
				entry(contract.Cabal(w.pot), contract.CashOut, usdc, payout.Neg()),
				entry(contract.User(op.UserID), contract.Wallet, usdc, payout)); err != nil {
				return err
			}
			return w.step(ctx, tx, op, contract.Submitted, contract.Completed)
		},
		failed: func(ctx context.Context, tx *db.Tx, op contract.Op) error {
			return w.step(ctx, tx, op, contract.Submitted, contract.Paying)
		},
	})
	return err
}

func (w *world) slice(
	before potState,
	user uuid.UUID,
	shares contract.Amount,
) ([]contract.Entry, contract.OpStatus, error) {
	asset, pot, owner := contract.SharesOf(w.pot), contract.Cabal(w.pot), contract.User(user)
	entries := []contract.Entry{
		entry(owner, contract.Shares, asset, shares.Neg()), entry(pot, contract.Issued, asset, shares),
	}
	next := contract.Paying
	for mint, holding := range map[string]contract.Amount{usdc: before.cash, stock: before.units} {
		slice, err := contract.SliceOf(holding, shares, before.shares)
		if err != nil {
			return nil, next, err
		}
		if slice.IsZero() {
			continue
		}
		entries = append(entries, shift(pot, contract.Treasury, contract.CashOut, mint, slice)...)
		if mint == stock {
			next = contract.Selling
		}
	}
	return entries, next, nil
}
