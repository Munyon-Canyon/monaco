package app

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type Cycle struct {
	Ledger
	uow   *db.UnitOfWork
	chain contract.Chain
	now   func() time.Time

	mu            sync.Mutex
	firstMissedAt map[uuid.UUID]time.Time
}

func NewCycle(uow *db.UnitOfWork, chain contract.Chain, now func() time.Time) *Cycle {
	return &Cycle{uow: uow, chain: chain, now: now, firstMissedAt: map[uuid.UUID]time.Time{}}
}

func (c *Cycle) Send(ctx context.Context, opID uuid.UUID, flow contract.Flow) error {
	if err := faultpoint.Hit(ctx, faultpoint.AfterCreate); err != nil {
		return err
	}
	op, token, isLeased, err := c.lease(ctx, opID)
	if err != nil || !isLeased {
		return err
	}
	signed, err := flow.Sign(ctx, op)
	if err != nil {
		return errs.Wrap(err, "sign "+string(op.Kind))
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterSign); err != nil {
		return err
	}
	attempt := contract.ChainTx{Status: contract.ChainSigned, Bytes: signed.Bytes}
	err = c.uow.Do(ctx, func(tx *db.Tx) error {
		attempt.ID, err = c.SaveSigned(ctx, tx, opID, token, signed)
		if err != nil {
			return err
		}
		return flow.Submitted(ctx, tx, op, signed.Signature)
	})
	if err != nil {
		return err
	}
	return c.broadcast(ctx, attempt)
}

func (c *Cycle) lease(ctx context.Context, opID uuid.UUID) (op contract.Op, token uuid.UUID, isLeased bool, err error) {
	err = c.uow.Do(ctx, func(tx *db.Tx) error {
		op, err = c.Op(ctx, tx, opID)
		if err != nil || !domain.CanSign(op.Kind, op.Status) {
			return err
		}
		token, isLeased, err = c.Lease(ctx, tx, opID, op.Status)
		return err
	})
	return op, token, isLeased, err
}

func (c *Cycle) broadcast(ctx context.Context, attempt contract.ChainTx) error {
	if err := c.chain.Broadcast(ctx, attempt.Bytes); err != nil {
		return errs.WrapCode(err, errs.Unavailable, errs.Unavailable, "broadcast saved transaction")
	}
	if err := faultpoint.Hit(ctx, faultpoint.AfterBroadcast); err != nil {
		return err
	}
	if attempt.Status != contract.ChainSigned {
		return nil
	}
	return c.uow.Do(ctx, func(tx *db.Tx) error {
		_, err := c.MarkChain(
			ctx,
			tx,
			attempt.ID,
			contract.ChainSigned,
			contract.ChainResult{Status: contract.ChainSent},
		)
		return err
	})
}

func (c *Cycle) Confirm(ctx context.Context, opID uuid.UUID, flow contract.Flow) error {
	attempts, err := c.ChainTxs(ctx, c.uow, opID)
	if err != nil {
		return err
	}
	if len(attempts) == 0 || !domain.CanMark(attempts[0].Status, contract.ChainLanded) {
		return nil
	}
	attempt := attempts[0]
	head, err := c.chain.FinalizedHead(ctx)
	if err != nil {
		return errs.Wrap(err, "read finalized head")
	}
	sighting, err := c.chain.Status(ctx, attempt.Signature, head.Slot)
	if err != nil {
		return errs.Wrap(err, "read signature status")
	}
	isPastHeight := domain.IsPastLastValidHeight(attempt.LastValidBlockHeight, head)
	if sighting.State != contract.SightingMissing || !isPastHeight {
		c.forgetMiss(attempt.ID)
	}
	switch sighting.State {
	case contract.SightingFinalized:
		return c.settle(ctx, attempt, flow, contract.ChainResult{
			Status: contract.ChainLanded, Landing: sighting.Landing,
		})
	case contract.SightingRejected:
		return c.settle(ctx, attempt, flow, contract.ChainResult{Status: contract.ChainFailed, Reason: sighting.Reason})
	case contract.SightingPending:
		return nil
	case contract.SightingMissing:
		if !isPastHeight {
			return c.broadcast(ctx, attempt)
		}
		if !domain.IsExpiryProven(c.firstMiss(attempt.ID), c.now()) {
			return nil
		}
		return c.settle(ctx, attempt, flow, contract.ChainResult{
			Status: contract.ChainExpired, Reason: "missing twice after its last valid block height",
		})
	}
	return errs.New(errs.Internal, "the chain client returned no sighting")
}

func (c *Cycle) settle(
	ctx context.Context, attempt contract.ChainTx, flow contract.Flow, result contract.ChainResult,
) error {
	if err := faultpoint.Hit(ctx, faultpoint.AfterExecute); err != nil {
		return err
	}
	err := c.uow.Do(ctx, func(tx *db.Tx) error {
		op, err := c.lockedOp(ctx, tx, attempt.OpID)
		if err != nil {
			return err
		}
		isMarked, err := c.MarkChain(ctx, tx, attempt.ID, attempt.Status, result)
		if err != nil || !isMarked {
			return err
		}
		if result.Status == contract.ChainLanded {
			err = flow.Landed(ctx, tx, op, result.Landing)
		} else {
			err = flow.Failed(ctx, tx, op, result)
		}
		if err != nil {
			return err
		}
		return c.requireMovedOn(ctx, tx, op)
	})
	if err == nil {
		c.forgetMiss(attempt.ID)
	}
	return err
}

func (c *Cycle) lockedOp(ctx context.Context, tx *db.Tx, opID uuid.UUID) (contract.Op, error) {
	op, err := c.Op(ctx, tx, opID)
	if err != nil {
		return contract.Op{}, err
	}
	if op.CabalID != uuid.Nil {
		if err := c.LockCabal(ctx, tx, op.CabalID); err != nil {
			return contract.Op{}, err
		}
	}
	if op.UserID != uuid.Nil {
		if err := c.LockUser(ctx, tx, op.UserID); err != nil {
			return contract.Op{}, err
		}
	}
	return c.Op(ctx, tx, opID)
}

func (c *Cycle) requireMovedOn(ctx context.Context, tx *db.Tx, before contract.Op) error {
	after, err := c.Op(ctx, tx, before.ID)
	if err == nil && after.Status == before.Status {
		return errs.NewCode(errs.Internal, contract.IllegalMove,
			"the chain transaction ended and the "+string(before.Kind)+" op did not move")
	}
	return err
}

func (c *Cycle) firstMiss(attemptID uuid.UUID) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.firstMissedAt[attemptID]; !ok {
		c.firstMissedAt[attemptID] = c.now()
	}
	return c.firstMissedAt[attemptID]
}

func (c *Cycle) forgetMiss(attemptID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.firstMissedAt, attemptID)
}
