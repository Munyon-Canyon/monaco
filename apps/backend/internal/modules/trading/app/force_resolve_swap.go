package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type ForceResolve struct {
	OperatorID uuid.UUID
	SwapID     uuid.UUID
	Resolution ledger.OpStatus
	Reason     string
}

type evidence struct {
	Status      ledger.OpStatus    `json:"status"`
	ChainStatus ledger.ChainStatus `json:"chain_status"`
	Signature   string             `json:"signature"`
	LandedSlot  int64              `json:"landed_slot,omitempty"`
	ChainReason string             `json:"chain_reason,omitempty"`
}

type operatorFlow struct {
	swapFlow
	order     ForceResolve
	signature string
	isSettled bool
}

func (a App) ForceResolveSwap(ctx context.Context, order ForceResolve) error {
	order.Reason = strings.TrimSpace(order.Reason)
	isKnown := order.Resolution == ledger.Confirmed || order.Resolution == ledger.Failed
	if order.Reason == "" || !isKnown || order.OperatorID == uuid.Nil {
		return errs.New(errs.InvalidInput, "a force-resolve needs an operator, a resolution and a reason")
	}
	var swap ledger.Op
	var attempts []ledger.ChainTx
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		found, err := a.findSwap(ctx, tx, order.SwapID)
		if err != nil {
			return err
		}
		swap = found
		attempts, err = a.Money.Reader.ChainTxs(ctx, tx, swap.ID)
		return err
	})
	if err != nil {
		return err
	}
	isOverdue := swap.Status == ledger.Submitted && domain.IsLandingOverdue(swap.UpdatedAt, a.Now())
	if swap.Status != ledger.Stuck && !isOverdue || len(attempts) == 0 {
		return notStuck()
	}
	flow := &operatorFlow{swapFlow: swapFlow{a}, order: order, signature: attempts[0].Signature}
	if swap.Status == ledger.Stuck {
		return flow.resolveStuck(ctx, attempts[0])
	}
	return flow.resolveSubmitted(ctx)
}

func (f *operatorFlow) resolveSubmitted(ctx context.Context) error {
	if err := f.Money.Cycle.Confirm(ctx, f.order.SwapID, f); err != nil {
		return rpcError(err)
	}
	if f.isSettled {
		return nil
	}
	now, err := f.Money.Reader.Op(ctx, f.UoW, f.order.SwapID)
	if err != nil {
		return err
	}
	if now.Status != ledger.Submitted {
		return notStuck()
	}
	return contradicted()
}

func (f *operatorFlow) resolveStuck(ctx context.Context, attempt ledger.ChainTx) error {
	head, err := f.Money.Chain.FinalizedHead(ctx)
	if err != nil {
		return rpcError(err)
	}
	sighting, err := f.Money.Chain.Status(ctx, attempt.Signature, head.Slot)
	if err != nil {
		return rpcError(err)
	}
	if sighting.State != ledger.SightingFinalized {
		return contradicted()
	}
	return f.UoW.Do(ctx, func(tx *db.Tx) error {
		op, err := f.lockedOp(ctx, tx, f.order.SwapID)
		if err != nil {
			return err
		}
		if op.Status != ledger.Stuck {
			return notStuck()
		}
		return f.Landed(ctx, tx, op, attempt.Landing)
	})
}

func (f *operatorFlow) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, landing ledger.Landing) error {
	if f.order.Resolution != ledger.Confirmed {
		return contradicted()
	}
	fill, err := f.fillOf(ctx, tx, op, landing)
	if err != nil {
		return err
	}
	f.isSettled, err = f.settle(ctx, tx, op, fill)
	if err != nil || !f.isSettled {
		return err
	}
	return f.audit(ctx, tx, op, evidence{
		Status: ledger.Confirmed, ChainStatus: ledger.ChainLanded, LandedSlot: landing.Slot,
	})
}

func (f *operatorFlow) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, result ledger.ChainResult) error {
	if f.order.Resolution != ledger.Failed {
		return contradicted()
	}
	var err error
	f.isSettled, err = f.fail(ctx, tx, op, failureCode(result))
	if err != nil || !f.isSettled {
		return err
	}
	return f.audit(ctx, tx, op, evidence{
		Status: ledger.Failed, ChainStatus: result.Status, ChainReason: result.Reason,
	})
}

func (f *operatorFlow) audit(ctx context.Context, tx *db.Tx, op ledger.Op, after evidence) error {
	after.Signature = f.signature
	beforeJSON, err := json.Marshal(map[string]ledger.OpStatus{"status": op.Status})
	if err != nil {
		return errs.Wrap(err, "encode swap before")
	}
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return errs.Wrap(err, "encode swap after")
	}
	return emit(ctx, tx, op.CabalID, events.ByAdmin(f.order.OperatorID), events.AdminAction{
		Action: "swap_force_resolve", TargetType: "swap", TargetID: op.ID.String(), Reason: f.order.Reason,
		Before: beforeJSON, After: afterJSON,
	})
}

func notStuck() error {
	return errs.NewCode(errs.Conflict, contract.SwapNotStuck, "the swap is not stuck")
}

func contradicted() error {
	return errs.New(errs.InvalidInput, "the chain does not support this resolution")
}

func rpcError(err error) error {
	if errs.ClassOf(err) == errs.Unavailable {
		return errs.WrapCode(err, errs.Unavailable, contract.RPCUnavailable, "read the chain")
	}
	return err
}
