package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/trading/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Proposal struct {
	ID          uuid.UUID
	CabalID     uuid.UUID
	AssetID     uuid.UUID
	Side        ledger.Side
	Amount      ledger.Amount
	SlippageBps int32
	MaxTradeBps int32
	IsPassed    bool
}

type Proposals interface {
	ForExecution(ctx context.Context, tx *db.Tx, proposalID uuid.UUID) (Proposal, error)
}

type Cabals interface {
	IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error)
	IsPaused(ctx context.Context, q db.Querier, cabalID uuid.UUID) (bool, error)
	IsActive(ctx context.Context, q db.Querier, cabalID uuid.UUID) (bool, error)
	SlippageBps(ctx context.Context, q db.Querier, cabalID uuid.UUID) (int32, error)
	PauseForStuckSwap(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
}

type Tradability string

const (
	Tradable   Tradability = "tradable"
	Untradable Tradability = "untradable"
	Paused     Tradability = "paused"
)

type Asset struct {
	Mint        string
	Tradability Tradability
}

type Market interface {
	Asset(ctx context.Context, q db.Querier, assetID uuid.UUID) (Asset, error)
	ByMint(ctx context.Context, q db.Querier, mint string) (Asset, error)
	Prices(ctx context.Context, q db.Querier, mints []string) (map[string]domain.Price, error)
}

type TopUps interface {
	EnsureRent(ctx context.Context, address string) error
}

type Signer interface {
	SignSwap(ctx context.Context, pot identity.Wallet, unsignedTx []byte) (ledger.SignedTx, error)
}

type ProposalPassed struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

func (ProposalPassed) EventType() string   { return "proposal.passed" }
func (ProposalPassed) EventVersion() int32 { return 1 }

type CashOutStarted struct {
	CashOutID uuid.UUID `json:"cash_out_id"`
	CabalID   uuid.UUID `json:"cabal_id"`
}

func (CashOutStarted) EventType() string   { return "cashout.started" }
func (CashOutStarted) EventVersion() int32 { return 1 }
