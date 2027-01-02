package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (Ledger) Op(ctx context.Context, q db.Querier, opID uuid.UUID) (contract.Op, error) {
	row, err := store.New(q).GetOp(ctx, opID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Op{}, errs.New(errs.NotFound, "no such money op")
	}
	if err != nil {
		return contract.Op{}, errs.Wrap(err, "read money op")
	}
	return toOp(row)
}

func (Ledger) List(ctx context.Context, q db.Querier, page contract.OpPage) ([]contract.Op, error) {
	statuses := make([]string, 0, len(page.Statuses))
	for _, status := range page.Statuses {
		statuses = append(statuses, string(status))
	}
	rows, err := store.New(q).ListOps(ctx, store.ListOpsParams{
		Kind: store.OpKind(page.Kind), Statuses: statuses, AfterID: page.AfterID, MaxRows: page.Limit,
	})
	if err != nil {
		return nil, errs.Wrap(err, "list money ops")
	}
	return toOps(rows)
}

func (Ledger) Children(ctx context.Context, q db.Querier, parentID uuid.UUID) ([]contract.Op, error) {
	rows, err := store.New(q).ListChildOps(ctx, parentID)
	if err != nil {
		return nil, errs.Wrap(err, "list child ops")
	}
	return toOps(rows)
}

func (Ledger) ChainTxs(ctx context.Context, q db.Querier, opID uuid.UUID) ([]contract.ChainTx, error) {
	rows, err := store.New(q).ListChainTxs(ctx, opID)
	if err != nil {
		return nil, errs.Wrap(err, "list chain transactions")
	}
	return toChainTxs(rows)
}

func (Ledger) OpBalance(
	ctx context.Context, q db.Querier, opID uuid.UUID, account contract.Account, asset string,
) (contract.Amount, error) {
	sum, err := store.New(q).GetOpBalance(ctx, store.GetOpBalanceParams{
		OpID: opID, Account: store.LedgerAccount(account), Asset: asset,
	})
	return amount(sum), errs.Wrap(err, "read op balance")
}

func (Ledger) Balance(
	ctx context.Context, q db.Querier, owner contract.Owner, account contract.Account, asset string,
) (contract.Amount, error) {
	balance, err := store.New(q).GetBalance(ctx, store.GetBalanceParams{
		OwnerKind: store.OwnerKind(owner.Kind), OwnerID: owner.ID, Account: store.LedgerAccount(account), Asset: asset,
	})
	return amount(balance), errs.Wrap(err, "read balance")
}

func (Ledger) Balances(ctx context.Context, q db.Querier, owner contract.Owner) ([]contract.Balance, error) {
	rows, err := store.New(q).ListBalances(ctx, store.ListBalancesParams{
		OwnerKind: store.OwnerKind(owner.Kind), OwnerID: owner.ID,
	})
	balances := make([]contract.Balance, 0, len(rows))
	for _, row := range rows {
		balances = append(balances, contract.Balance{
			Account: contract.Account(row.Account), Asset: row.Asset, Amount: amount(row.Amount),
		})
	}
	return balances, errs.Wrap(err, "list balances")
}

func (Ledger) Holders(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]contract.Holder, error) {
	rows, err := store.New(q).ListShareHolders(ctx, cabalID)
	holders := make([]contract.Holder, 0, len(rows))
	for _, row := range rows {
		holders = append(holders, contract.Holder{UserID: row.UserID, Shares: amount(row.Shares)})
	}
	return holders, errs.Wrap(err, "list share holders")
}

func (Ledger) CabalSeq(ctx context.Context, q db.Querier, cabalID uuid.UUID) (int64, error) {
	seq, err := store.New(q).GetCabalSeq(ctx, cabalID)
	return seq, errs.Wrap(err, "read cabal sequence")
}

func (Ledger) Activity(
	ctx context.Context, q db.Querier, cabalID uuid.UUID, beforeSeq int64, limit int32,
) ([]contract.Activity, error) {
	rows, err := store.New(q).ListCabalActivity(ctx, store.ListCabalActivityParams{
		CabalID: cabalID, BeforeSeq: beforeSeq, MaxRows: limit,
	})
	activity := make([]contract.Activity, 0, len(rows))
	for _, row := range rows {
		activity = append(activity, contract.Activity{
			ID:         row.ID,
			OpID:       row.OpID,
			Kind:       contract.TxnKind(row.Kind),
			CabalSeq:   row.CabalSeq,
			UserID:     row.UserID.Bytes,
			ProposalID: row.ProposalID.Bytes,
			Side:       contract.Side(row.Side.TradeSide),
			Asset:      row.Asset,
			Amount:     amount(row.Amount),
			Units:      amount(row.Units),
			CreatedAt:  row.CreatedAt,
		})
	}
	return activity, errs.Wrap(err, "list cabal activity")
}

func (Ledger) Net(
	ctx context.Context, q db.Querier, cabalID, userID uuid.UUID, from, to time.Time,
) (contract.NetFlow, error) {
	row, err := store.New(q).NetCabalFlows(ctx, store.NetCabalFlowsParams{
		CabalID: cabalID, UserID: nullID(userID), FromAt: from, ToAt: to,
	})
	return contract.NetFlow{In: amount(row.PaidIn), Out: amount(row.PaidOut)}, errs.Wrap(err, "read net flow")
}

func (Ledger) ChainTxBySignature(
	ctx context.Context, q db.Querier, signature string,
) (contract.ChainTx, bool, error) {
	row, err := store.New(q).GetChainTxBySignature(ctx, signature)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ChainTx{}, false, nil
	}
	if err != nil {
		return contract.ChainTx{}, false, errs.Wrap(err, "find chain transaction")
	}
	tx, err := toChainTx(row)
	return tx, err == nil, err
}

func (Ledger) LatestSwapOf(ctx context.Context, q db.Querier, proposalID uuid.UUID) (contract.Op, bool, error) {
	return foundOp(store.New(q).GetLatestProposalSwap(ctx, proposalID))
}

func (Ledger) OnrampByLinkToken(ctx context.Context, q db.Querier, linkTokenHash string) (contract.Op, bool, error) {
	return foundOp(store.New(q).GetOnrampByLinkToken(ctx, linkTokenHash))
}

func foundOp(row store.MoneyOp, err error) (contract.Op, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Op{}, false, nil
	}
	if err != nil {
		return contract.Op{}, false, errs.Wrap(err, "find money op")
	}
	op, err := toOp(row)
	return op, err == nil, err
}

func (Ledger) HasLiveTrade(ctx context.Context, q db.Querier, cabalID uuid.UUID) (bool, error) {
	isLive, err := store.New(q).HasLiveTrade(ctx, cabalID)
	return isLive, errs.Wrap(err, "look for a live trade")
}
