package app

import (
	"encoding/json"
	"math/big"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func nullID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

func nullText(text string) pgtype.Text { return pgtype.Text{String: text, Valid: text != ""} }

func numeric(a contract.Amount) pgtype.Numeric { return pgtype.Numeric{Int: a.Big(), Valid: true} }

func nullNumeric(a contract.Amount) pgtype.Numeric {
	if a.IsZero() {
		return pgtype.Numeric{}
	}
	return numeric(a)
}

func amount(n pgtype.Numeric) contract.Amount {
	if !n.Valid {
		return contract.Amount{}
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n.Exp)), nil)
	return contract.AmountFromBig(scale.Mul(scale, n.Int))
}

func encode(detail any) ([]byte, error) {
	if detail == nil {
		return []byte("{}"), nil
	}
	body, err := json.Marshal(detail)
	return body, errs.Wrap(err, "encode op detail")
}

func toOp(row store.MoneyOp) (contract.Op, error) {
	var detail struct {
		Destination string `json:"destination"`
	}
	if err := json.Unmarshal(row.Detail, &detail); err != nil {
		return contract.Op{}, errs.Wrap(err, "decode op detail")
	}
	return contract.Op{
		ID:          row.ID,
		Kind:        contract.OpKind(row.Kind),
		Status:      contract.OpStatus(row.Status),
		RequestKey:  row.RequestKey,
		ParentID:    row.ParentID.Bytes,
		UserID:      row.UserID.Bytes,
		CabalID:     row.CabalID.Bytes,
		ProposalID:  row.ProposalID.Bytes,
		Side:        contract.Side(row.Side.TradeSide),
		Asset:       row.Asset,
		Amount:      amount(row.Amount),
		Units:       amount(row.Units),
		Destination: detail.Destination,
		Detail:      row.Detail,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func toOps(rows []store.MoneyOp) ([]contract.Op, error) {
	ops := make([]contract.Op, 0, len(rows))
	for _, row := range rows {
		op, err := toOp(row)
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func toChainTx(row store.ChainTx) (contract.ChainTx, error) {
	tx := contract.ChainTx{
		ID:                   row.ID,
		OpID:                 row.OpID.Bytes,
		Kind:                 contract.ChainKind(row.Kind),
		Destination:          row.Destination.String,
		Status:               contract.ChainStatus(row.Status),
		Bytes:                row.SignedTx,
		Signature:            row.Signature,
		LastValidBlockHeight: row.LastValidBlockHeight,
		Landing:              contract.Landing{Slot: row.LandedSlot.Int64},
		Reason:               row.Error.String,
	}
	if row.Deltas == nil {
		return tx, nil
	}
	return tx, errs.Wrap(json.Unmarshal(row.Deltas, &tx.Landing.Deltas), "decode chain deltas")
}

func toChainTxs(rows []store.ChainTx) ([]contract.ChainTx, error) {
	txs := make([]contract.ChainTx, 0, len(rows))
	for _, row := range rows {
		tx, err := toChainTx(row)
		if err != nil {
			return nil, err
		}
		txs = append(txs, tx)
	}
	return txs, nil
}
