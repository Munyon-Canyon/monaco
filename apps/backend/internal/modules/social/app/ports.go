package app

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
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

type TradeCard struct {
	Side      string `json:"side"`
	AmountIn  string `json:"amount_in"`
	AmountOut string `json:"amount_out"`
}

type Realtime interface {
	Publish(ctx context.Context, channel, messageID string, body json.RawMessage) error
	Token(ctx context.Context, userID uuid.UUID, channels []string) (json.RawMessage, error)
	Revoke(ctx context.Context, userID uuid.UUID) error
}

type ReportGauge interface {
	SetOpenReports(ctx context.Context, open int64)
}
