package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type OpKind string

const (
	OpDeposit  OpKind = "deposit"
	OpBounce   OpKind = "bounce"
	OpOnramp   OpKind = "onramp"
	OpFund     OpKind = "fund"
	OpWithdraw OpKind = "withdraw"
	OpCashOut  OpKind = "cash_out"
	OpSwap     OpKind = "swap"
	OpRefund   OpKind = "refund"
)

type OpStatus string

const (
	Authorized OpStatus = "authorized"
	Created    OpStatus = "created"
	Opened     OpStatus = "opened"
	Queued     OpStatus = "queued"
	Waiting    OpStatus = "waiting"
	Blocked    OpStatus = "blocked"
	Detected   OpStatus = "detected"
	Held       OpStatus = "held"
	Selling    OpStatus = "selling"
	Paying     OpStatus = "paying"
	Signing    OpStatus = "signing"
	Submitted  OpStatus = "submitted"
	Landed     OpStatus = "landed"
	Stuck      OpStatus = "stuck"
	Refunding  OpStatus = "refunding"
	Credited   OpStatus = "credited"
	Confirmed  OpStatus = "confirmed"
	Settled    OpStatus = "settled"
	Completed  OpStatus = "completed"
	Bounced    OpStatus = "bounced"
	Refunded   OpStatus = "refunded"
	Cancelled  OpStatus = "cancelled"
	Expired    OpStatus = "expired"
	Failed     OpStatus = "failed"
)

type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

type OpenOp struct {
	Kind        OpKind
	Status      OpStatus
	RequestKey  string
	ParentID    uuid.UUID
	UserID      uuid.UUID
	CabalID     uuid.UUID
	ProposalID  uuid.UUID
	Side        Side
	Asset       string
	Amount      Amount
	Units       Amount
	Destination string
	Detail      any
}

type Op struct {
	ID          uuid.UUID
	Kind        OpKind
	Status      OpStatus
	RequestKey  string
	ParentID    uuid.UUID
	UserID      uuid.UUID
	CabalID     uuid.UUID
	ProposalID  uuid.UUID
	Side        Side
	Asset       string
	Amount      Amount
	Units       Amount
	Destination string
	Detail      json.RawMessage
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type OwnerKind string

const (
	UserOwner  OwnerKind = "user"
	CabalOwner OwnerKind = "cabal"
)

type Owner struct {
	Kind OwnerKind
	ID   uuid.UUID
}

func User(id uuid.UUID) Owner  { return Owner{UserOwner, id} }
func Cabal(id uuid.UUID) Owner { return Owner{CabalOwner, id} }

type Account string

const (
	Wallet     Account = "wallet"
	HeldCash   Account = "held"
	Shares     Account = "shares"
	Treasury   Account = "treasury"
	Venue      Account = "venue"
	Inbound    Account = "inbound"
	CashOut    Account = "cashout"
	Quarantine Account = "quarantine"
	Issued     Account = "issued"
	External   Account = "external"
)

func SharesOf(cabalID uuid.UUID) string { return "shares:" + cabalID.String() }

type TxnKind string

const (
	DepositTxn      TxnKind = "deposit"
	WithdrawHold    TxnKind = "withdraw_hold"
	WithdrawLand    TxnKind = "withdraw_land"
	WithdrawRelease TxnKind = "withdraw_release"
	FundHold        TxnKind = "fund_hold"
	FundRelease     TxnKind = "fund_release"
	FundLand        TxnKind = "fund_land"
	FundMint        TxnKind = "fund_mint"
	RefundLand      TxnKind = "refund_land"
	BounceDetect    TxnKind = "bounce_detect"
	BounceLand      TxnKind = "bounce_land"
	CashOutStart    TxnKind = "cash_out_start"
	CashOutSell     TxnKind = "cash_out_sell"
	CashOutReturn   TxnKind = "cash_out_return"
	CashOutPay      TxnKind = "cash_out_pay"
	SwapReserve     TxnKind = "swap_reserve"
	SwapFill        TxnKind = "swap_fill"
	SwapRelease     TxnKind = "swap_release"
)

type Entry struct {
	Owner   Owner
	Account Account
	Asset   string
	Amount  Amount
}

type Txn struct {
	OpID    uuid.UUID
	Kind    TxnKind
	Entries []Entry
}

type Balance struct {
	Account Account
	Asset   string
	Amount  Amount
}

type ChainStatus string

const (
	ChainSigned  ChainStatus = "signed"
	ChainSent    ChainStatus = "sent"
	ChainLanded  ChainStatus = "landed"
	ChainFailed  ChainStatus = "failed"
	ChainExpired ChainStatus = "expired"
)

type ChainKind string

const (
	ChainFund     ChainKind = "fund"
	ChainWithdraw ChainKind = "withdraw"
	ChainPayout   ChainKind = "payout"
	ChainBounce   ChainKind = "bounce"
	ChainRefund   ChainKind = "refund"
	ChainSwap     ChainKind = "swap"
	ChainTopUp    ChainKind = "topup"
)

type SignedTx struct {
	ID                   uuid.UUID
	Bytes                []byte
	Signature            string
	LastValidBlockHeight int64
}

type Delta struct {
	Address string `json:"address"`
	Mint    string `json:"mint"`
	Amount  Amount `json:"amount"`
}

type Landing struct {
	Slot   int64
	Deltas []Delta
}

type ChainResult struct {
	Status  ChainStatus
	Landing Landing
	Reason  string
}

type ChainTx struct {
	ID                   uuid.UUID
	OpID                 uuid.UUID
	Kind                 ChainKind
	Destination          string
	Status               ChainStatus
	Bytes                []byte
	Signature            string
	LastValidBlockHeight int64
	Landing              Landing
	Reason               string
}

type Activity struct {
	ID         uuid.UUID
	OpID       uuid.UUID
	Kind       TxnKind
	CabalSeq   int64
	UserID     uuid.UUID
	ProposalID uuid.UUID
	Side       Side
	Asset      string
	Amount     Amount
	Units      Amount
	CreatedAt  time.Time
}

type Holder struct {
	UserID uuid.UUID
	Shares Amount
}

type NetFlow struct{ In, Out Amount }

type OpPage struct {
	Kind     OpKind
	Statuses []OpStatus
	AfterID  uuid.UUID
	Limit    int32
}
