package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type OwnerKind string

const (
	UserOwner  OwnerKind = "user"
	CabalOwner OwnerKind = "cabal"
)

type WalletOwner struct {
	Kind OwnerKind
	ID   uuid.UUID
}

func OfUser(id uuid.UUID) WalletOwner  { return WalletOwner{Kind: UserOwner, ID: id} }
func OfCabal(id uuid.UUID) WalletOwner { return WalletOwner{Kind: CabalOwner, ID: id} }

type Wallet struct {
	ID            uuid.UUID
	Owner         WalletOwner
	PrivyWalletID string
	Address       string
	Cursors       map[string]string
}

type CursorMove struct {
	WalletID     uuid.UUID
	TokenAccount string
	From         string
	To           string
}

type Wallets interface {
	Get(ctx context.Context, q db.Querier, owner WalletOwner) (Wallet, error)
	ByAddress(ctx context.Context, q db.Querier, address string) (wallet Wallet, isFound bool, err error)
	List(ctx context.Context, q db.Querier, kind OwnerKind, after uuid.UUID, limit int32) ([]Wallet, error)
	AttachPotWallet(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, wallet auth.Wallet) error
	AdvanceCursor(ctx context.Context, tx *db.Tx, move CursorMove) (isMoved bool, err error)
}
