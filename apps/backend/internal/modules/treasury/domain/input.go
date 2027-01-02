package domain

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	usdcDecimals = 6
	minFund      = 1_000_000
)

var (
	usdcPattern  = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,6})?$`) //nolint:gochecknoglobals // compiled once
	sharePattern = regexp.MustCompile(`^[0-9]{1,38}$`)                //nolint:gochecknoglobals // compiled once
)

func ParseUSDC(text string) (*big.Int, error) {
	if !usdcPattern.MatchString(text) {
		return nil, errs.New(errs.InvalidInput, "a USDC amount has at most 6 decimals")
	}
	whole, fraction, _ := strings.Cut(text, ".")
	micros, _ := new(big.Int).SetString(whole+fraction+strings.Repeat("0", usdcDecimals-len(fraction)), 10)
	return micros, nil
}

func ParseFundAmount(text string) (*big.Int, error) {
	amount, err := ParseUSDC(text)
	if err != nil {
		return nil, err
	}
	if amount.Cmp(big.NewInt(minFund)) < 0 {
		return nil, errs.New(errs.InvalidInput, "a fund is at least 1 USDC")
	}
	return amount, nil
}

func ParseShares(text string) (*big.Int, error) {
	if !sharePattern.MatchString(text) {
		return nil, errs.New(errs.InvalidInput, "shares are a whole number")
	}
	shares, _ := new(big.Int).SetString(text, 10)
	if shares.Sign() == 0 {
		return nil, errs.New(errs.InvalidInput, "a cash-out needs at least one share")
	}
	return shares, nil
}

func IsWithinOnePercent(actual, expected *big.Int) bool {
	gap := new(big.Int).Sub(actual, expected)
	return gap.Abs(gap).Mul(gap, big.NewInt(100)).Cmp(expected) <= 0
}
