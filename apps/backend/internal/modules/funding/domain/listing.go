package domain

import "math/big"

const dustMicros = 10_000

type Listing struct {
	Decimals       int
	MicrosPerToken *big.Int
}

func USDCListing() Listing {
	return Listing{Decimals: usdcDecimals, MicrosPerToken: big.NewInt(1_000_000)}
}

func (l Listing) IsDust(units *big.Int) bool {
	if l.MicrosPerToken == nil {
		return false
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(l.Decimals)), nil)
	value := new(big.Int).Mul(units, l.MicrosPerToken)
	return value.Cmp(scale.Mul(scale, big.NewInt(dustMicros))) < 0
}
