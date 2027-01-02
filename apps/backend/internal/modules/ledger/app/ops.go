package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (Ledger) Open(ctx context.Context, tx *db.Tx, op contract.OpenOp) (contract.Op, contract.Opening, error) {
	if !domain.CanOpen(op.Kind, op.Status) {
		return contract.Op{}, false, illegalMove(op.Kind, "nothing", op.Status)
	}
	detail, err := encode(op.Detail)
	if err != nil {
		return contract.Op{}, false, err
	}
	q := store.New(tx)
	opening := contract.IsNew
	row, err := q.InsertOp(ctx, store.InsertOpParams{
		Kind:        store.OpKind(op.Kind),
		Status:      store.OpStatus(op.Status),
		RequestKey:  op.RequestKey,
		ParentID:    nullID(op.ParentID),
		UserID:      nullID(op.UserID),
		CabalID:     nullID(op.CabalID),
		ProposalID:  nullID(op.ProposalID),
		Side:        store.NullTradeSide{TradeSide: store.TradeSide(op.Side), Valid: op.Side != ""},
		Asset:       op.Asset,
		Amount:      nullNumeric(op.Amount),
		Units:       nullNumeric(op.Units),
		Detail:      detail,
		Destination: nullText(op.Destination),
		IsTerminal:  domain.IsTerminal(op.Kind, op.Status),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		opening = contract.IsExisting
		row, err = q.GetOpByRequestKey(ctx, op.RequestKey)
	}
	if err != nil {
		return contract.Op{}, false, openError(err)
	}
	opened, err := toOp(row)
	if err != nil {
		return contract.Op{}, false, err
	}
	if !isSameRequest(op, opened) {
		return contract.Op{}, false, errs.New(
			errs.IdempotencyKeyReused,
			"the request key belongs to a different request",
		)
	}
	return opened, opening, nil
}

func openError(err error) error {
	switch db.ViolatedConstraint(err) {
	case "money_ops_live_sell_key",
		"money_ops_live_cash_out_key",
		"money_ops_live_trade_key",
		"money_ops_one_refund_key":
		return errs.WrapCode(err, errs.Conflict, contract.LiveOpExists, "open money op")
	default:
		return errs.Wrap(err, "open money op")
	}
}

func isSameRequest(want contract.OpenOp, have contract.Op) bool {
	type owners struct{ parent, user, cabal, proposal uuid.UUID }
	return want.Kind == have.Kind && want.Side == have.Side && want.Asset == have.Asset &&
		want.Destination == have.Destination && want.Amount.Cmp(have.Amount) == 0 && want.Units.Cmp(have.Units) == 0 &&
		owners{want.ParentID, want.UserID, want.CabalID, want.ProposalID} ==
			owners{have.ParentID, have.UserID, have.CabalID, have.ProposalID}
}

func (l Ledger) Move(
	ctx context.Context, tx *db.Tx, opID uuid.UUID, from, to contract.OpStatus, detailPatch any,
) (bool, error) {
	op, err := l.Op(ctx, tx, opID)
	if err != nil {
		return false, err
	}
	if !domain.CanMove(op.Kind, from, to) {
		return false, illegalMove(op.Kind, from, to)
	}
	return move(ctx, tx, op, from, to, detailPatch)
}

func (l Ledger) Retry(ctx context.Context, tx *db.Tx, opID uuid.UUID) (bool, error) {
	op, err := l.Op(ctx, tx, opID)
	if err != nil {
		return false, err
	}
	if !domain.CanRetry(op.Kind) {
		return false, illegalMove(op.Kind, contract.Failed, contract.Signing)
	}
	return move(ctx, tx, op, contract.Failed, contract.Signing, nil)
}

func move(
	ctx context.Context, tx *db.Tx, op contract.Op, from, to contract.OpStatus, detailPatch any,
) (bool, error) {
	patch, err := encode(detailPatch)
	if err != nil {
		return false, err
	}
	moved, err := store.New(tx).MoveOp(ctx, store.MoveOpParams{
		ID: op.ID, FromStatus: store.OpStatus(from), ToStatus: store.OpStatus(to),
		DetailPatch: patch, IsTerminal: domain.IsTerminal(op.Kind, to),
	})
	return moved == 1, errs.Wrap(err, "move money op")
}

func illegalMove(kind contract.OpKind, from, to contract.OpStatus) error {
	return errs.NewCode(errs.Internal, contract.IllegalMove,
		string(kind)+" cannot go from "+string(from)+" to "+string(to))
}
