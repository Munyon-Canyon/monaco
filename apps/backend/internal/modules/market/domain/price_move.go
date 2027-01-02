package domain

import (
	"math/big"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
)

const (
	bpsScale    = 10_000
	bigMoveBps  = 500
	noDirection = contract.Direction("")
)

type Move struct {
	Direction contract.Direction
	ChangeBps int64
}

func (m Move) IsBig() bool { return m.Direction != noDirection }

func MoveSince(open, price *big.Int) Move {
	if open.Sign() <= 0 {
		return Move{}
	}
	change := new(big.Int).Sub(price, open)
	change.Mul(change, big.NewInt(bpsScale)).Quo(change, open)
	switch bps := change.Int64(); {
	case bps >= bigMoveBps:
		return Move{Direction: contract.Up, ChangeBps: bps}
	case bps <= -bigMoveBps:
		return Move{Direction: contract.Down, ChangeBps: bps}
	}
	return Move{}
}
