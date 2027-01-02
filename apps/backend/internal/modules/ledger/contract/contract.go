package contract

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Opening bool

const (
	IsNew      Opening = true
	IsExisting Opening = false
)

type Locks interface {
	LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
	LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error
}

type Ops interface {
	Open(ctx context.Context, tx *db.Tx, op OpenOp) (Op, Opening, error)
	Move(ctx context.Context, tx *db.Tx, opID uuid.UUID, from, to OpStatus, detailPatch any) (bool, error)
	Retry(ctx context.Context, tx *db.Tx, opID uuid.UUID) (bool, error)
}

type Book interface {
	Post(ctx context.Context, tx *db.Tx, txn Txn) error
}

type Attempts interface {
	Lease(ctx context.Context, tx *db.Tx, opID uuid.UUID, from OpStatus) (token uuid.UUID, isLeased bool, err error)
	SaveSigned(ctx context.Context, tx *db.Tx, opID, leaseToken uuid.UUID, signed SignedTx) (uuid.UUID, error)
	MarkChain(ctx context.Context, tx *db.Tx, chainTxID uuid.UUID, from ChainStatus, result ChainResult) (bool, error)
}

type TopUps interface {
	SaveSignedTopUp(ctx context.Context, tx *db.Tx, destination string, signed SignedTx) (uuid.UUID, error)
	LiveTopUps(ctx context.Context, q db.Querier) ([]ChainTx, error)
	CountTopUps(ctx context.Context, q db.Querier, destination string, after time.Time) (int64, error)
}

type Store interface {
	Locks
	Ops
	Book
	Attempts
	TopUps
}

type OpReader interface {
	Op(ctx context.Context, q db.Querier, opID uuid.UUID) (Op, error)
	List(ctx context.Context, q db.Querier, page OpPage) ([]Op, error)
	Children(ctx context.Context, q db.Querier, parentID uuid.UUID) ([]Op, error)
	ChainTxs(ctx context.Context, q db.Querier, opID uuid.UUID) ([]ChainTx, error)
	OpBalance(ctx context.Context, q db.Querier, opID uuid.UUID, account Account, asset string) (Amount, error)
}

type BalanceReader interface {
	Balance(ctx context.Context, q db.Querier, owner Owner, account Account, asset string) (Amount, error)
	Balances(ctx context.Context, q db.Querier, owner Owner) ([]Balance, error)
	Holders(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]Holder, error)
	CabalSeq(ctx context.Context, q db.Querier, cabalID uuid.UUID) (int64, error)
	Activity(ctx context.Context, q db.Querier, cabalID uuid.UUID, beforeSeq int64, limit int32) ([]Activity, error)
}

type Finder interface {
	ChainTxBySignature(ctx context.Context, q db.Querier, signature string) (tx ChainTx, isFound bool, err error)
	LatestSwapOf(ctx context.Context, q db.Querier, proposalID uuid.UUID) (swap Op, isFound bool, err error)
	OnrampByLinkToken(ctx context.Context, q db.Querier, linkTokenHash string) (onramp Op, isFound bool, err error)
	HasLiveTrade(ctx context.Context, q db.Querier, cabalID uuid.UUID) (bool, error)
}

type Reader interface {
	OpReader
	BalanceReader
	Finder
}

type Flows interface {
	Net(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID, from, to time.Time) (NetFlow, error)
}

type Flow interface {
	Sign(ctx context.Context, op Op) (SignedTx, error)
	Submitted(ctx context.Context, tx *db.Tx, op Op, signature string) error
	Landed(ctx context.Context, tx *db.Tx, op Op, landing Landing) error
	Failed(ctx context.Context, tx *db.Tx, op Op, result ChainResult) error
}

type Cycle interface {
	Send(ctx context.Context, opID uuid.UUID, flow Flow) error
	Confirm(ctx context.Context, opID uuid.UUID, flow Flow) error
}

type FinalizedHead struct {
	BlockHeight int64
	Slot        int64
}

type SightingState int

const (
	SightingMissing SightingState = iota + 1
	SightingPending
	SightingFinalized
	SightingRejected
)

type Sighting struct {
	State   SightingState
	Landing Landing
	Reason  string
}

type Chain interface {
	Broadcast(ctx context.Context, signedTx []byte) error
	FinalizedHead(ctx context.Context) (FinalizedHead, error)
	Status(ctx context.Context, signature string, minContextSlot int64) (Sighting, error)
}
