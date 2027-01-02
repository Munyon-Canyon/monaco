package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/big"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const pageSize = 200

type TokenAccount struct {
	Address string
	Mint    string
	Balance *big.Int
}

type ChainReader interface {
	TokenAccounts(ctx context.Context, owner string) ([]TokenAccount, error)
	TransactionsAfter(ctx context.Context, tokenAccount, signature string) ([]domain.Transaction, error)
	Lamports(ctx context.Context, address string) (int64, error)
}

type Chain interface {
	ChainReader
	ledger.Chain
}

type Transfer struct {
	From   identity.Wallet
	To     string
	Mint   string
	Amount ledger.Amount
}

type Signer interface {
	SignTransfer(ctx context.Context, transfer Transfer) (ledger.SignedTx, error)
	SignTopUp(ctx context.Context, address string, lamports int64) (ledger.SignedTx, error)
	ReleaseSponsorship(ctx context.Context, tx *db.Tx, chainTxID uuid.UUID) error
}

type App struct {
	UoW     *db.UnitOfWork
	Ledger  ledger.Store
	Reader  ledger.Reader
	Cycle   ledger.Cycle
	Wallets identity.Wallets
	Chain   Chain
	Signer  Signer
	Assets  market.Assets
	Prices  market.Prices
	Pauses  cabal.Lifecycle
	USDC    string
	Log     *slog.Logger
	Now     func() time.Time
	Wait    func(ctx context.Context, d time.Duration) error
	Memory  *Memory
}

type opDetail struct {
	Failure         errs.Code  `json:"failure,omitempty"`
	AuthorizedUntil *time.Time `json:"authorized_until,omitempty"`
	LinkTokenHash   string     `json:"link_token_hash,omitempty"`
	LinkExpiresAt   *time.Time `json:"link_expires_at,omitempty"`
	OpenedAt        *time.Time `json:"opened_at,omitempty"`
	PrivySessionID  string     `json:"privy_session_id,omitempty"`
}

func detailOf(op ledger.Op) (opDetail, error) {
	var detail opDetail
	err := json.Unmarshal(op.Detail, &detail)
	return detail, errs.Wrap(err, "decode "+string(op.Kind)+" detail")
}

func emit(ctx context.Context, tx *db.Tx, subject uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(subject.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func shift(owner ledger.Owner, from, to ledger.Account, asset string, amount ledger.Amount) []ledger.Entry {
	return []ledger.Entry{
		{Owner: owner, Account: from, Asset: asset, Amount: amount.Neg()},
		{Owner: owner, Account: to, Asset: asset, Amount: amount},
	}
}

func (a App) move(
	ctx context.Context, tx *db.Tx, op ledger.Op, from, to ledger.OpStatus, patch any,
) error {
	isMoved, err := a.Ledger.Move(ctx, tx, op.ID, from, to, patch)
	if err == nil && !isMoved {
		return errs.New(errs.Conflict, "the "+string(op.Kind)+" is no longer "+string(from))
	}
	return err
}

func (a App) lastAttempt(ctx context.Context, tx *db.Tx, op ledger.Op) (ledger.ChainTx, error) {
	attempts, err := a.Reader.ChainTxs(ctx, tx, op.ID)
	if err == nil && len(attempts) == 0 {
		err = errs.New(errs.Internal, "the "+string(op.Kind)+" has no chain transaction")
	}
	if err != nil {
		return ledger.ChainTx{}, err
	}
	return attempts[0], nil
}

func (a App) eachOp(
	ctx context.Context, kind ledger.OpKind, statuses []ledger.OpStatus,
	run func(ctx context.Context, op ledger.Op) error,
) error {
	var failures []error
	for after := uuid.Nil; ; {
		ops, err := a.Reader.List(ctx, a.UoW, ledger.OpPage{
			Kind: kind, Statuses: statuses, AfterID: after, Limit: pageSize,
		})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, op := range ops {
			failures = append(failures, run(ctx, op))
			after = op.ID
		}
		if len(ops) < pageSize {
			return errors.Join(failures...)
		}
	}
}

func (a App) eachWallet(
	ctx context.Context, kind identity.OwnerKind, run func(ctx context.Context, wallet identity.Wallet) error,
) error {
	var failures []error
	for after := uuid.Nil; ; {
		wallets, err := a.Wallets.List(ctx, a.UoW, kind, after, pageSize)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, wallet := range wallets {
			failures = append(failures, run(ctx, wallet))
			after = wallet.ID
		}
		if len(wallets) < pageSize {
			return errors.Join(failures...)
		}
	}
}

func rpcError(err error, msg string) error {
	if errs.ClassOf(err) == errs.Unavailable {
		return errs.WrapCode(err, errs.Unavailable, contract.RPCUnavailable, msg)
	}
	return errs.Wrap(err, msg)
}

func signerError(err error, msg string) error {
	if errs.CodeOf(err) == errs.Unavailable {
		return errs.WrapCode(err, errs.Unavailable, identity.PrivyUnavailable, msg)
	}
	return errs.Wrap(err, msg)
}
