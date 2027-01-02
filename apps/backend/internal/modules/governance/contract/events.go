package contract

import (
	"time"

	"github.com/google/uuid"
)

type ProposalCreated struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	ProposerID uuid.UUID `json:"proposer_id"`
	Side       Side      `json:"side"`
	AssetID    uuid.UUID `json:"asset_id"`
	Amount     int64     `json:"amount,string"`
}

type VoteCast struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	VoterID    uuid.UUID `json:"voter_id"`
}

type ProposalPassed struct {
	ProposalID     uuid.UUID `json:"proposal_id"`
	CabalID        uuid.UUID `json:"cabal_id"`
	Side           Side      `json:"side"`
	AssetID        uuid.UUID `json:"asset_id"`
	Amount         int64     `json:"amount,string"`
	QuoteOutAmount int64     `json:"quote_out_amount,string"`
	QuotedAt       time.Time `json:"quoted_at"`
	SlippageBps    int32     `json:"slippage_bps"`
	MaxTradeBps    int32     `json:"max_trade_bps"`
}

type ProposalFailed struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

type ProposalExpired struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

type ProposalWithdrawn struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

type ProposalVoided struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

func (ProposalCreated) EventType() string   { return "proposal.created" }
func (ProposalCreated) EventVersion() int32 { return 1 }

func (VoteCast) EventType() string   { return "vote.cast" }
func (VoteCast) EventVersion() int32 { return 1 }

func (ProposalPassed) EventType() string   { return "proposal.passed" }
func (ProposalPassed) EventVersion() int32 { return 1 }

func (ProposalFailed) EventType() string   { return "proposal.failed" }
func (ProposalFailed) EventVersion() int32 { return 1 }

func (ProposalExpired) EventType() string   { return "proposal.expired" }
func (ProposalExpired) EventVersion() int32 { return 1 }

func (ProposalWithdrawn) EventType() string   { return "proposal.withdrawn" }
func (ProposalWithdrawn) EventVersion() int32 { return 1 }

func (ProposalVoided) EventType() string   { return "proposal.voided" }
func (ProposalVoided) EventVersion() int32 { return 1 }
