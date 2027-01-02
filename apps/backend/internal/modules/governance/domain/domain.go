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
	Available   int64
	ValueMicros *big.Int
	PotMicros   int64
	MaxTradeBps int32
}

func (t Trade) Check() error {
	if t.Amount > t.Available {
		if t.Side == contract.Buy {
			return errs.NewCode(errs.Conflict, contract.PotExceeded, "the pot holds less cash than the buy")
		}
		return errs.NewCode(errs.Conflict, contract.CabalSharesShort, "the pot holds fewer units than the sell")
	}
	trade := new(big.Int).Mul(t.ValueMicros, big.NewInt(wholeBps))
	limit := new(big.Int).Mul(big.NewInt(t.PotMicros), big.NewInt(int64(t.MaxTradeBps)))
	if trade.Cmp(limit) > 0 {
		return errs.NewCode(errs.Conflict, contract.OverTradeCap, "the trade is over the cabal's cap")
	}
	return nil
}

func MarkValue(units, microsPerToken int64, decimals int32) *big.Int {
	value := new(big.Int).Mul(big.NewInt(units), big.NewInt(microsPerToken))
	return value.Quo(value, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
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
