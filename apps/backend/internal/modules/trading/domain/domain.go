package domain

import (
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	wholeBps        = 10_000
	marketFloorBps  = 300
	maxPriceAge     = 150 * time.Second
	signingPatience = 10 * time.Minute
	landingPatience = 10 * time.Minute
	pricingPatience = time.Hour
)

type SwapDetail struct {
	SlippageBps int32     `json:"slippage_bps,omitempty"`
	MaxTradeBps int32     `json:"max_trade_bps,omitempty"`
	ReservedAt  time.Time `json:"reserved_at,omitzero"`
	Code        errs.Code `json:"code,omitempty"`
}

type Price struct {
	Micros *big.Int
	Units  *big.Int
}

func PriceOfUnits(microsPerShare *big.Int, sharesNum, sharesDen int64, decimals int16) Price {
	unitsPerToken := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	return Price{
		Micros: new(big.Int).Mul(microsPerShare, big.NewInt(sharesNum)),
		Units:  unitsPerToken.Mul(unitsPerToken, big.NewInt(sharesDen)),
	}
}

func IsFreshPrice(micros *big.Int, at, now time.Time) bool {
	return micros.Sign() > 0 && now.Sub(at) <= maxPriceAge
}

func (p Price) ValueOf(units *big.Int) *big.Int { return mulDiv(units, p.Micros, p.Units) }

func (p Price) UnitsFor(micros *big.Int) *big.Int { return mulDiv(micros, p.Units, p.Micros) }

func mulDiv(a, b, divisor *big.Int) *big.Int {
	product := new(big.Int).Mul(a, b)
	return product.Quo(product, divisor)
}

func lessBps(amount *big.Int, bps int32) *big.Int {
	return mulDiv(amount, big.NewInt(wholeBps-int64(bps)), big.NewInt(wholeBps))
}

func MinOutput(quoted, atMarket *big.Int, slippageBps int32) *big.Int {
	bySlippage, byMarket := lessBps(quoted, slippageBps), lessBps(atMarket, marketFloorBps)
	if bySlippage.Cmp(byMarket) > 0 {
		return bySlippage
	}
	return byMarket
}

func IsCapped(maxTradeBps int32) bool { return maxTradeBps < wholeBps }

func IsOverCap(trade, pot *big.Int, maxTradeBps int32) bool {
	scaledTrade := new(big.Int).Mul(trade, big.NewInt(wholeBps))
	return scaledTrade.Cmp(new(big.Int).Mul(pot, big.NewInt(int64(maxTradeBps)))) > 0
}

func IsRetryable(code errs.Code) bool {
	return slices.Contains([]errs.Code{
		contract.PriceMoved, contract.NoRoute, contract.JupiterUnavailable, contract.SwapFailed,
		contract.InsufficientFunds,
	}, code)
}

func IsSigningOverdue(reservedAt, now time.Time) bool { return now.Sub(reservedAt) >= signingPatience }

func IsLandingOverdue(submittedAt, now time.Time) bool { return now.Sub(submittedAt) > landingPatience }

func IsPricingOverdue(openedAt, now time.Time) bool { return now.Sub(openedAt) >= pricingPatience }

func IsFinalSigningFailure(code errs.Code) bool {
	return slices.Contains([]errs.Code{contract.NoRoute, contract.PriceMoved, contract.SwapFailed}, code)
}

type Move struct {
	Mint   string
	Amount *big.Int
}

type Fill struct {
	Spent    *big.Int
	Received *big.Int
	Strays   []Move
}

func ReadFill(moves []Move, inputMint, outputMint string) Fill {
	fill := Fill{Spent: new(big.Int), Received: new(big.Int)}
	strays := map[string]*big.Int{}
	for _, move := range moves {
		switch move.Mint {
		case inputMint:
			fill.Spent.Sub(fill.Spent, move.Amount)
		case outputMint:
			fill.Received.Add(fill.Received, move.Amount)
		default:
			if strays[move.Mint] == nil {
				strays[move.Mint] = new(big.Int)
			}
			strays[move.Mint].Add(strays[move.Mint], move.Amount)
		}
	}
	for _, mint := range slices.Sorted(maps.Keys(strays)) {
		if strays[mint].Sign() != 0 {
			fill.Strays = append(fill.Strays, Move{mint, strays[mint]})
		}
	}
	return fill
}

func (f Fill) IsExpected(reserved *big.Int) bool {
	return len(f.Strays) == 0 && f.Received.Sign() > 0 && f.Spent.Sign() > 0 && f.Spent.Cmp(reserved) <= 0
}
