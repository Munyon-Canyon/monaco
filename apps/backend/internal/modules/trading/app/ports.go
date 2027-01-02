package app

import (
	"context"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Mints interface {
	ByMint(ctx context.Context, q db.Querier, mint string) (market.Asset, error)
}

type TopUps interface {
	EnsureRent(ctx context.Context, address string) error
}

type Signer interface {
	SignSwap(ctx context.Context, pot identity.Wallet, unsignedTx []byte) (ledger.SignedTx, error)
}
