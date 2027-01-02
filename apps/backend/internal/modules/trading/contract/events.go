package contract

import (
	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Trade struct {
	SwapID     uuid.UUID `json:"swap_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	ProposalID uuid.UUID `json:"proposal_id,omitzero"`
	ParentID   uuid.UUID `json:"parent_id,omitzero"`
	Asset      string    `json:"asset"`
	Side       Side      `json:"side"`
}

type TradeBlocked struct {
	Trade
	Code errs.Code `json:"code"`
}

func (TradeBlocked) EventType() string   { return "trade.blocked" }
func (TradeBlocked) EventVersion() int32 { return 1 }

type TradeSubmitted struct {
	Trade
	Signature string `json:"signature"`
}

func (TradeSubmitted) EventType() string   { return "trade.submitted" }
func (TradeSubmitted) EventVersion() int32 { return 1 }

type TradeConfirmed struct {
	Trade
	Spent    string `json:"spent"`
	Received string `json:"received"`
}

func (TradeConfirmed) EventType() string   { return "trade.confirmed" }
func (TradeConfirmed) EventVersion() int32 { return 1 }

type TradeFailed struct {
	Trade
	Code errs.Code `json:"code"`
}

func (TradeFailed) EventType() string   { return "trade.failed" }
func (TradeFailed) EventVersion() int32 { return 1 }

type TradeRetryRequested struct {
	Trade
	FailedSwapID uuid.UUID `json:"failed_swap_id"`
	RequestedBy  uuid.UUID `json:"requested_by"`
}

func (TradeRetryRequested) EventType() string   { return "trade.retry_requested" }
func (TradeRetryRequested) EventVersion() int32 { return 1 }

type ProposalExecuted struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	SwapID     uuid.UUID `json:"swap_id"`
}

func (ProposalExecuted) EventType() string   { return "proposal.executed" }
func (ProposalExecuted) EventVersion() int32 { return 1 }

type ProposalExecutionBlocked struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	SwapID     uuid.UUID `json:"swap_id"`
	Code       errs.Code `json:"code"`
}

func (ProposalExecutionBlocked) EventType() string   { return "proposal.execution_blocked" }
func (ProposalExecutionBlocked) EventVersion() int32 { return 1 }
