package contract

import (
	"math/big"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Amount struct{ v *big.Int }

func NewAmount(units int64) Amount { return Amount{big.NewInt(units)} }

func AmountFromBig(units *big.Int) Amount { return Amount{new(big.Int).Set(units)} }

func ParseAmount(text string) (Amount, error) {
	v, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return Amount{}, errs.New(errs.InvalidInput, "an amount must be a whole number of base units")
	}
	return Amount{v}, nil
}

func (a Amount) Big() *big.Int {
	if a.v == nil {
		return new(big.Int)
	}
	return new(big.Int).Set(a.v)
}

func (a Amount) Add(b Amount) Amount { return Amount{new(big.Int).Add(a.Big(), b.Big())} }
func (a Amount) Sub(b Amount) Amount { return Amount{new(big.Int).Sub(a.Big(), b.Big())} }
func (a Amount) Neg() Amount         { return Amount{new(big.Int).Neg(a.Big())} }
func (a Amount) Cmp(b Amount) int    { return a.Big().Cmp(b.Big()) }
func (a Amount) Sign() int           { return a.Big().Sign() }
func (a Amount) IsZero() bool        { return a.Sign() == 0 }
func (a Amount) String() string      { return a.Big().String() }

func (a Amount) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

func (a *Amount) UnmarshalText(text []byte) error {
	parsed, err := ParseAmount(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}
