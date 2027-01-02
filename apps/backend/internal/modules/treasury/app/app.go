package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type CabalStatus struct {
	IsPaused    bool
	IsBanned    bool
	IsWoundDown bool
}

type Cabals interface {
	Status(ctx context.Context, q db.Querier, cabalID uuid.UUID) (CabalStatus, error)
	IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error)
	WindingDown(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
	MarkWoundDown(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
}

type Catalog interface {
	ByMint(ctx context.Context, q db.Querier, mints []string) ([]market.Asset, error)
}

type Transfer struct {
	From   identity.Wallet
	To     string
	Mint   string
	Amount ledger.Amount
}

type Transfers interface {
	Sign(ctx context.Context, transfer Transfer) (ledger.SignedTx, error)
	TokenBalance(ctx context.Context, address, mint string) (ledger.Amount, error)
}

type Rent interface {
	EnsureRent(ctx context.Context, address string) error
}

type App struct {
	UoW       *db.UnitOfWork
	Store     ledger.Store
	Reader    ledger.Reader
	Cycle     ledger.Cycle
	Users     identity.People
	Wallets   identity.Wallets
	Cabals    Cabals
	Catalog   Catalog
	Prices    market.Prices
	Transfers Transfers
	Rent      Rent
	USDC      string
	Log       *slog.Logger
	Now       func() time.Time
}

type detail struct {
	Slice         map[string]ledger.Amount `json:"slice,omitempty"`
	WindDownRound int64                    `json:"wind_down_round,omitempty"`
	Failure       errs.Code                `json:"failure,omitempty"`
}

func detailOf(op ledger.Op) (detail, error) {
	var d detail
	return d, errs.Wrap(json.Unmarshal(op.Detail, &d), "decode op detail")
}

func (a App) lockOp(ctx context.Context, tx *db.Tx, opID uuid.UUID) (ledger.Op, error) {
	op, err := a.Reader.Op(ctx, tx, opID)
	if err != nil {
		return ledger.Op{}, err
	}
	if err := a.lockBoth(ctx, tx, op.CabalID, op.UserID); err != nil {
		return ledger.Op{}, err
	}
	return a.Reader.Op(ctx, tx, opID)
}

func (a App) lockBoth(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID) error {
	if err := a.Store.LockCabal(ctx, tx, cabalID); err != nil {
		return err
	}
	return a.Store.LockUser(ctx, tx, userID)
}

func (a App) step(ctx context.Context, tx *db.Tx, op ledger.Op, from, to ledger.OpStatus, patch any) error {
	isMoved, err := a.Store.Move(ctx, tx, op.ID, from, to, patch)
	if err == nil && !isMoved {
		return errs.New(errs.Conflict, "the "+string(op.Kind)+" op is no longer "+string(from))
	}
	return err
}

func (a App) post(ctx context.Context, tx *db.Tx, op ledger.Op, kind ledger.TxnKind, entries ...ledger.Entry) error {
	return a.Store.Post(ctx, tx, ledger.Txn{OpID: op.ID, Kind: kind, Entries: entries})
}

func (a App) signTransfer(
	ctx context.Context, from, to identity.WalletOwner, amount ledger.Amount,
) (ledger.SignedTx, error) {
	source, err := a.Wallets.Get(ctx, a.UoW, from)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	destination, err := a.Wallets.Get(ctx, a.UoW, to)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	if err := a.Rent.EnsureRent(ctx, source.Address); err != nil {
		return ledger.SignedTx{}, err
	}
	return a.Transfers.Sign(ctx, Transfer{From: source, To: destination.Address, Mint: a.USDC, Amount: amount})
}

func (a App) confirm(ctx context.Context, opID uuid.UUID, flow ledger.Flow) error {
	return rpcError(a.Cycle.Confirm(ctx, opID, flow))
}

func (a App) send(ctx context.Context, opID uuid.UUID, flow ledger.Flow) error {
	return rpcError(a.Cycle.Send(ctx, opID, flow))
}

func rpcError(err error) error {
	if errs.ClassOf(err) == errs.Unavailable && errs.CodeOf(err) != identity.PrivyUnavailable {
		return errs.WrapCode(err, errs.Unavailable, contract.RPCUnavailable, "reach the chain")
	}
	return err
}

func (a App) signatureOf(ctx context.Context, tx *db.Tx, op ledger.Op) (string, error) {
	attempts, err := a.Reader.ChainTxs(ctx, tx, op.ID)
	if err != nil {
		return "", err
	}
	if len(attempts) == 0 {
		return "", errs.New(errs.Internal, "the "+string(op.Kind)+" op landed with no chain transaction")
	}
	return attempts[0].Signature, nil
}

func (a App) alert(ctx context.Context, op ledger.Op, problem string) {
	a.Log.ErrorContext(ctx, "treasury needs an operator", slog.String("problem", problem),
		slog.String("op_id", op.ID.String()), slog.String("cabal_id", op.CabalID.String()))
}

func emit(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(cabalID.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func entry(owner ledger.Owner, account ledger.Account, asset string, amount ledger.Amount) ledger.Entry {
	return ledger.Entry{Owner: owner, Account: account, Asset: asset, Amount: amount}
}

func mintEntries(cabalID, userID uuid.UUID, shares ledger.Amount) []ledger.Entry {
	if shares.IsZero() {
		return nil
	}
	asset := ledger.SharesOf(cabalID)
	return []ledger.Entry{
		entry(ledger.Cabal(cabalID), ledger.Issued, asset, shares.Neg()),
		entry(ledger.User(userID), ledger.Shares, asset, shares),
	}
}
