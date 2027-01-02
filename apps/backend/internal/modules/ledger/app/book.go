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

func (Ledger) Post(ctx context.Context, tx *db.Tx, txn contract.Txn) error {
	posting, err := domain.NewPosting(txn)
	if err != nil {
		return err
	}
	for _, owner := range posting.Owners {
		if !tx.Holds(db.LockClass(owner.Kind), owner.ID) {
			return errs.NewCode(errs.Internal, contract.LockNotHeld,
				string(txn.Kind)+" posts to a "+string(owner.Kind)+" it has not locked")
		}
	}
	q := store.New(tx)
	txnID, err := q.InsertTxn(ctx, store.InsertTxnParams{
		OpID: posting.OpID, Kind: store.LedgerTxnKind(posting.Kind), CabalID: nullID(posting.CabalID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewCode(
			errs.Internal,
			contract.InvalidPosting,
			string(txn.Kind)+" names another cabal's op, or none",
		)
	}
	if db.ViolatedConstraint(err) == "ledger_txns_op_id_kind_key" {
		return errs.WrapCode(err, errs.Conflict, contract.AlreadyPosted, "post "+string(txn.Kind))
	}
	if err != nil {
		return errs.Wrap(err, "insert ledger transaction")
	}
	if err := q.InsertEntries(ctx, entryRows(txnID, posting.Entries)); err != nil {
		return errs.Wrap(err, "insert ledger entries")
	}
	return applyToBalances(ctx, q, txnID, len(posting.Entries))
}

func applyToBalances(ctx context.Context, q *store.Queries, txnID uuid.UUID, entries int) error {
	if err := q.EnsureBalances(ctx, txnID); err != nil {
		return errs.Wrap(err, "ensure balances")
	}
	applied, err := q.ApplyEntriesToBalances(ctx, txnID)
	if db.ViolatedConstraint(err) == "balances_no_overdraft" {
		return errs.WrapCode(err, errs.Conflict, contract.InsufficientBalance, "apply ledger entries")
	}
	if err != nil {
		return errs.Wrap(err, "apply ledger entries")
	}
	if applied != int64(entries) {
		return errs.NewCode(errs.Internal, contract.InvalidPosting, "the balances did not take every entry")
	}
	return nil
}

func entryRows(txnID uuid.UUID, entries []contract.Entry) store.InsertEntriesParams {
	rows := store.InsertEntriesParams{TxnID: txnID}
	for _, entry := range entries {
		rows.OwnerKinds = append(rows.OwnerKinds, string(entry.Owner.Kind))
		rows.OwnerIds = append(rows.OwnerIds, entry.Owner.ID)
		rows.Accounts = append(rows.Accounts, string(entry.Account))
		rows.Assets = append(rows.Assets, entry.Asset)
		rows.Amounts = append(rows.Amounts, numeric(entry.Amount))
	}
	return rows
}
