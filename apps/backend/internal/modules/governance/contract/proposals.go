package contract

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

type Choice string

const (
	Yes Choice = "yes"
	No  Choice = "no"
)

type Status string

const (
	Open             Status = "open"
	Passed           Status = "passed"
	Failed           Status = "failed"
	Expired          Status = "expired"
	Withdrawn        Status = "withdrawn"
	Voided           Status = "voided"
	Executed         Status = "executed"
	ExecutionBlocked Status = "execution_blocked"
)

type Proposal struct {
	ID             uuid.UUID `json:"id"`
	CabalID        uuid.UUID `json:"cabal_id"`
	ProposerID     uuid.UUID `json:"proposer_id"`
	Side           Side      `json:"side"`
	AssetID        uuid.UUID `json:"asset_id"`
	Amount         int64     `json:"amount,string"`
	QuoteOutAmount int64     `json:"quote_out_amount,string"`
	QuotedAt       time.Time `json:"quoted_at"`
	ThresholdVotes int32     `json:"threshold_votes"`
	VoterCount     int32     `json:"voter_count"`
	SlippageBps    int32     `json:"slippage_bps"`
	MaxTradeBps    int32     `json:"max_trade_bps"`
	Status         Status    `json:"status"`
	ExpiresAt      time.Time `json:"expires_at"`
	CreatedAt      time.Time `json:"created_at"`
}

type Totals struct {
	Yes int32 `json:"yes"`
	No  int32 `json:"no"`
}

type Card struct {
	Status         Status  `json:"status"`
	VotedCount     int32   `json:"voted_count"`
	VoterCount     int32   `json:"voter_count"`
	ThresholdVotes int32   `json:"threshold_votes"`
	MyChoice       *Choice `json:"my_choice"`
	Totals         *Totals `json:"totals"`
}

type Proposals interface {
	Proposal(ctx context.Context, q db.Querier, id uuid.UUID) (Proposal, error)
	ForExecution(ctx context.Context, tx *db.Tx, id uuid.UUID) (Proposal, error)
	Card(ctx context.Context, q db.Querier, id, viewer uuid.UUID) (Card, error)
	OpenFor(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]Proposal, error)
	UncastVoters(ctx context.Context, q db.Querier, id uuid.UUID) ([]uuid.UUID, error)
}
