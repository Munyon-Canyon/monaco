package app

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type ProposalCard struct {
	Status     string `json:"status"`
	Side       string `json:"side"`
	Amount     string `json:"amount"`
	VotesCast  int32  `json:"votes_cast"`
	VoterCount int32  `json:"voter_count"`
	Yes        *int32 `json:"yes"`
	No         *int32 `json:"no"`
}

type Proposals interface {
	Cards(
		ctx context.Context, q db.Querier, ids []uuid.UUID, viewerID uuid.UUID,
	) (map[uuid.UUID]ProposalCard, error)
}

type TradeCard struct {
	Side      string `json:"side"`
	AmountIn  string `json:"amount_in"`
	AmountOut string `json:"amount_out"`
}

type Trades interface {
	Cards(ctx context.Context, q db.Querier, swapIDs []uuid.UUID) (map[uuid.UUID]TradeCard, error)
}

type Realtime interface {
	Publish(ctx context.Context, channel, messageID string, body json.RawMessage) error
	Token(ctx context.Context, userID uuid.UUID, channels []string) (json.RawMessage, error)
	Revoke(ctx context.Context, userID uuid.UUID) error
}

type ReportGauge interface {
	SetOpenReports(ctx context.Context, open int64)
}
