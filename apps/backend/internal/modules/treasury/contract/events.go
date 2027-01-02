package contract

import (
	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type FundSubmitted struct {
	FundID    uuid.UUID `json:"fund_id"`
	CabalID   uuid.UUID `json:"cabal_id"`
	UserID    uuid.UUID `json:"user_id"`
	Amount    string    `json:"amount"`
	Signature string    `json:"signature"`
}

func (FundSubmitted) EventType() string   { return "cabal.fund_submitted" }
func (FundSubmitted) EventVersion() int32 { return 1 }

type Funded struct {
	FundID  uuid.UUID `json:"fund_id"`
	CabalID uuid.UUID `json:"cabal_id"`
	UserID  uuid.UUID `json:"user_id"`
	Amount  string    `json:"amount"`
	Shares  string    `json:"shares"`
}

func (Funded) EventType() string   { return "cabal.funded" }
func (Funded) EventVersion() int32 { return 1 }

type FundFailed struct {
	FundID  uuid.UUID `json:"fund_id"`
	CabalID uuid.UUID `json:"cabal_id"`
	UserID  uuid.UUID `json:"user_id"`
	Amount  string    `json:"amount"`
	Failure errs.Code `json:"failure"`
}

func (FundFailed) EventType() string   { return "cabal.fund_failed" }
func (FundFailed) EventVersion() int32 { return 1 }

type FundRefunded struct {
	FundID    uuid.UUID `json:"fund_id"`
	RefundID  uuid.UUID `json:"refund_id"`
	CabalID   uuid.UUID `json:"cabal_id"`
	UserID    uuid.UUID `json:"user_id"`
	Amount    string    `json:"amount"`
	Signature string    `json:"signature"`
}

func (FundRefunded) EventType() string   { return "cabal.fund_refunded" }
func (FundRefunded) EventVersion() int32 { return 1 }

type CashOutStarted struct {
	CashOutID uuid.UUID         `json:"cash_out_id"`
	CabalID   uuid.UUID         `json:"cabal_id"`
	UserID    uuid.UUID         `json:"user_id"`
	Shares    string            `json:"shares"`
	Slice     map[string]string `json:"slice"`
}

func (CashOutStarted) EventType() string   { return "cashout.started" }
func (CashOutStarted) EventVersion() int32 { return 1 }

type CashOutCompleted struct {
	CashOutID uuid.UUID `json:"cash_out_id"`
	CabalID   uuid.UUID `json:"cabal_id"`
	UserID    uuid.UUID `json:"user_id"`
	Amount    string    `json:"amount"`
	Signature string    `json:"signature"`
}

func (CashOutCompleted) EventType() string   { return "cashout.completed" }
func (CashOutCompleted) EventVersion() int32 { return 1 }

type CashOutPartial struct {
	CashOutID      uuid.UUID `json:"cash_out_id"`
	CabalID        uuid.UUID `json:"cabal_id"`
	UserID         uuid.UUID `json:"user_id"`
	ReturnedShares string    `json:"returned_shares"`
	Failure        errs.Code `json:"failure"`
}

func (CashOutPartial) EventType() string   { return "cashout.partial" }
func (CashOutPartial) EventVersion() int32 { return 1 }

type CashOutFailed struct {
	CashOutID      uuid.UUID `json:"cash_out_id"`
	CabalID        uuid.UUID `json:"cabal_id"`
	UserID         uuid.UUID `json:"user_id"`
	ReturnedShares string    `json:"returned_shares"`
	Failure        errs.Code `json:"failure,omitempty"`
}

func (CashOutFailed) EventType() string   { return "cashout.failed" }
func (CashOutFailed) EventVersion() int32 { return 1 }
