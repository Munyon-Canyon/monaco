package contract

import (
	"math/big"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func MulDiv(a, b, divisor Amount) (Amount, error) {
	quotient, _, err := mulDivRem(a, b, divisor)
	return quotient, err
}

func MulDivCeil(a, b, divisor Amount) (Amount, error) {
	quotient, remainder, err := mulDivRem(a, b, divisor)
	if err == nil && remainder.Sign() > 0 {
		quotient = quotient.Add(NewAmount(1))
	}
	return quotient, err
}

func mulDivRem(a, b, divisor Amount) (quotient, remainder Amount, err error) {
	if a.Sign() < 0 || b.Sign() < 0 || divisor.Sign() <= 0 {
		return Amount{}, Amount{}, errs.New(
			errs.InvalidInput,
			"share math takes no negative amount and no zero divisor",
		)
	}
	product := new(big.Int).Mul(a.Big(), b.Big())
	q, r := new(big.Int).QuoRem(product, divisor.Big(), new(big.Int))
	return Amount{q}, Amount{r}, nil
}

func MintShares(paid, totalShares, potValue Amount) (Amount, error) {
	if totalShares.IsZero() {
		return paid, nil
	}
	if potValue.Sign() <= 0 {
		return Amount{}, errs.NewCode(errs.Conflict, PotValueZero, "the pot has shares outstanding and no value")
	}
	return MulDiv(paid, totalShares, potValue)
}

func SliceOf(holding, shares, totalShares Amount) (Amount, error) {
	if shares.Cmp(totalShares) > 0 {
		return Amount{}, errs.New(errs.InvalidInput, "a slice is at most the whole pot")
	}
	return MulDiv(holding, shares, totalShares)
}

func SharesToBurn(payout, totalShares, potValue Amount) (Amount, error) {
	if potValue.Sign() <= 0 {
		return Amount{}, errs.NewCode(errs.Conflict, PotValueZero, "the pot has shares outstanding and no value")
	}
	return MulDivCeil(payout, totalShares, potValue)
}
