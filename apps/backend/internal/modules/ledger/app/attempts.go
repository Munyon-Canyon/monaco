package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const leaseFor = 2 * time.Minute

func (l Ledger) Lease(
	ctx context.Context, tx *db.Tx, opID uuid.UUID, from contract.OpStatus,
) (uuid.UUID, bool, error) {
	op, err := l.Op(ctx, tx, opID)
	if err != nil {
		return uuid.Nil, false, err
	}
	if !domain.CanSign(op.Kind, from) {
		return uuid.Nil, false, illegalMove(op.Kind, from, contract.Signing)
	}
	token, err := store.New(tx).LeaseOp(ctx, store.LeaseOpParams{
		ID: opID, FromStatus: store.OpStatus(from),
		Lease: pgtype.Interval{Microseconds: leaseFor.Microseconds(), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return token, err == nil, errs.Wrap(err, "lease money op")
}

func (l Ledger) SaveSigned(
	ctx context.Context, tx *db.Tx, opID, leaseToken uuid.UUID, signed contract.SignedTx,
) (uuid.UUID, error) {
	op, err := l.Op(ctx, tx, opID)
	if err != nil {
		return uuid.Nil, err
	}
	kind := store.ChainKind(op.Kind)
	if op.Kind == contract.OpCashOut {
		kind = store.ChainKindPayout
	}
	id, err := store.New(tx).SaveSigned(ctx, store.SaveSignedParams{
		OpID: opID, LeaseToken: leaseToken, ID: nullID(signed.ID), Kind: kind,
		SignedTx: signed.Bytes, Signature: signed.Signature, LastValidBlockHeight: signed.LastValidBlockHeight,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errs.NewCode(errs.Conflict, contract.LeaseLost, "another worker took the op, drop these bytes")
	}
	return id, errs.Wrap(err, "save signed transaction")
}

func (Ledger) MarkChain(
	ctx context.Context, tx *db.Tx, chainTxID uuid.UUID, from contract.ChainStatus, result contract.ChainResult,
) (bool, error) {
	if !domain.CanMark(from, result.Status) {
		return false, errs.NewCode(errs.Internal, contract.IllegalMove,
			"a chain transaction cannot go from "+string(from)+" to "+string(result.Status))
	}
	params := store.MarkChainParams{
		ID: chainTxID, FromStatus: store.ChainStatus(from), ToStatus: store.ChainStatus(result.Status),
		Error: nullText(result.Reason),
	}
	if result.Status == contract.ChainFailed && result.Reason == "" {
		params.Error = nullText("rejected without a reason")
	}
	if result.Status == contract.ChainLanded {
		deltas, err := json.Marshal(append([]contract.Delta{}, result.Landing.Deltas...))
		if err != nil {
			return false, errs.Wrap(err, "encode chain deltas")
		}
		params.Deltas = deltas
		params.LandedSlot = pgtype.Int8{Int64: result.Landing.Slot, Valid: true}
	}
	marked, err := store.New(tx).MarkChain(ctx, params)
	return marked == 1, errs.Wrap(err, "mark chain transaction")
}

func (Ledger) SaveSignedTopUp(
	ctx context.Context, tx *db.Tx, destination string, signed contract.SignedTx,
) (uuid.UUID, error) {
	id, err := store.New(tx).SaveSignedTopUp(ctx, store.SaveSignedTopUpParams{
		ID: nullID(signed.ID), SignedTx: signed.Bytes, Signature: signed.Signature,
		LastValidBlockHeight: signed.LastValidBlockHeight, Destination: destination,
	})
	if db.ViolatedConstraint(err) == "chain_txs_live_topup_key" {
		return uuid.Nil, errs.WrapCode(err, errs.Conflict, contract.LiveTopUpExists, "save signed top-up")
	}
	return id, errs.Wrap(err, "save signed top-up")
}

func (Ledger) LiveTopUps(ctx context.Context, q db.Querier) ([]contract.ChainTx, error) {
	rows, err := store.New(q).ListLiveTopUps(ctx)
	if err != nil {
		return nil, errs.Wrap(err, "list live top-ups")
	}
	return toChainTxs(rows)
}

func (Ledger) CountTopUps(ctx context.Context, q db.Querier, destination string, after time.Time) (int64, error) {
	count, err := store.New(q).CountTopUps(ctx, store.CountTopUpsParams{Destination: destination, CreatedAfter: after})
	return count, errs.Wrap(err, "count top-ups")
}
