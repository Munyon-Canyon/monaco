package app

import (
	"context"

	"github.com/google/uuid"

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

type CashOutStarted struct {
	CashOutID uuid.UUID `json:"cash_out_id"`
	CabalID   uuid.UUID `json:"cabal_id"`
}

func (CashOutStarted) EventType() string   { return "cashout.started" }
func (CashOutStarted) EventVersion() int32 { return 1 }
