package domain

import (
	"math/big"
	"strings"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	base58Alphabet  = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	addressBytes    = 32
	maxAddressChars = 44
)

func ParseAddress(text string) (string, error) {
	if text == "" || len(text) > maxAddressChars {
		return "", InvalidAddress()
	}
	value, radix := new(big.Int), big.NewInt(int64(len(base58Alphabet)))
	for _, char := range text {
		digit := strings.IndexRune(base58Alphabet, char)
		if digit < 0 {
			return "", InvalidAddress()
		}
		value.Add(value.Mul(value, radix), big.NewInt(int64(digit)))
	}
	leadingZeros := len(text) - len(strings.TrimLeft(text, "1"))
	if leadingZeros+len(value.Bytes()) != addressBytes {
		return "", InvalidAddress()
	}
	return text, nil
}

func InvalidAddress() error {
	return errs.NewCode(errs.InvalidInput, contract.InvalidAddress, "not a Solana address Monaco can send to")
}
