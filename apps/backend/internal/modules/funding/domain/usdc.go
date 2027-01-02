package domain

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const usdcDecimals = 6

var usdcPattern = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,6})?$`) //nolint:gochecknoglobals // compiled once

func ParseUSDC(text string) (*big.Int, error) {
	if !usdcPattern.MatchString(text) {
		return nil, errs.New(errs.InvalidInput, "a USDC amount is positive and has at most 6 decimals")
	}
	whole, fraction, _ := strings.Cut(text, ".")
	micros, _ := new(big.Int).SetString(whole+fraction+strings.Repeat("0", usdcDecimals-len(fraction)), 10)
	if micros.Sign() == 0 {
		return nil, errs.New(errs.InvalidInput, "a USDC amount is more than zero")
	}
	return micros, nil
}

func FormatUSDC(micros *big.Int) string {
	digits := micros.String()
	digits = strings.Repeat("0", max(0, usdcDecimals+1-len(digits))) + digits
	point := len(digits) - usdcDecimals
	return strings.TrimSuffix(strings.TrimRight(digits[:point]+"."+digits[point:], "0"), ".")
}
