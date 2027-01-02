package domain

import (
	"math/big"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const wholeBps = 10_000

func ThresholdVotes(voters int32, isUnanimous bool) int32 {
	if isUnanimous {
		return voters
	}
	return voters/2 + 1
}

func Verdict(yes, uncast, threshold int32) contract.Status {
	switch {
	case yes >= threshold:
		return contract.Passed
	case yes+uncast < threshold:
		return contract.Failed
	default:
		return contract.Open
	}
}

type Trade struct {
	Side        contract.Side
	Amount      int64
	Available   *big.Int
	ValueMicros *big.Int
	PotMicros   *big.Int
	MaxTradeBps int32
}

func (t Trade) Check() error {
	if big.NewInt(t.Amount).Cmp(t.Available) > 0 {
		if t.Side == contract.Buy {
			return errs.NewCode(errs.Conflict, contract.PotExceeded, "the pot holds less cash than the buy")
		}
		return errs.NewCode(errs.Conflict, contract.CabalSharesShort, "the pot holds fewer units than the sell")
	}
	trade := new(big.Int).Mul(t.ValueMicros, big.NewInt(wholeBps))
	limit := new(big.Int).Mul(t.PotMicros, big.NewInt(int64(t.MaxTradeBps)))
	if trade.Cmp(limit) > 0 {
		return errs.NewCode(errs.Conflict, contract.OverTradeCap, "the trade is over the cabal's cap")
	}
	return nil
}

type Mark struct {
	MicrosPerShare *big.Int
	Decimals       int16
	SharesNum      int64
	SharesDen      int64
}

func (m Mark) Value(units int64) *big.Int {
	value := new(big.Int).Mul(big.NewInt(units), m.MicrosPerShare)
	value.Mul(value, big.NewInt(m.SharesNum))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(m.Decimals)), nil)
	return value.Quo(value, scale.Mul(scale, big.NewInt(m.SharesDen)))
}

type TradeEvent string

const (
	TradeConfirmed      TradeEvent = "trade.confirmed"
	TradeBlocked        TradeEvent = "trade.blocked"
	TradeFailed         TradeEvent = "trade.failed"
	TradeRetryRequested TradeEvent = "trade.retry_requested"
)

func AfterTrade(from contract.Status, event TradeEvent) contract.Status {
	isFilled := event == TradeConfirmed
	isStopped := event == TradeBlocked || event == TradeFailed
	switch {
	case isFilled && (from == contract.Passed || from == contract.ExecutionBlocked || from == contract.Voided):
		return contract.Executed
	case isStopped && from == contract.Passed:
		return contract.ExecutionBlocked
	case event == TradeRetryRequested && from == contract.ExecutionBlocked:
		return contract.Passed
	default:
		return from
	}
}
