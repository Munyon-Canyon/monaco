package app

import (
	"context"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

type Signer interface {
	SignSwap(ctx context.Context, pot identity.Wallet, unsignedTx []byte) (ledger.SignedTx, error)
}
