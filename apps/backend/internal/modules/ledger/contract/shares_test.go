package contract_test

import (
	"math/big"
	"testing"
	"testing/quick"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const iterations = 20_000

type pot struct{ value, shares *big.Int }

func (p pot) isWorthAtLeastPerShare(q pot) bool {
	return new(big.Int).Mul(p.value, q.shares).Cmp(new(big.Int).Mul(q.value, p.shares)) >= 0
}

func amountOf(n uint64) contract.Amount {
	return contract.AmountFromBig(new(big.Int).SetUint64(n | 1))
}

func sum(a, b contract.Amount) *big.Int { return new(big.Int).Add(a.Big(), b.Big()) }

func checkProperty(t *testing.T, property any) {
	t.Helper()
	if err := quick.Check(property, &quick.Config{MaxCount: iterations}); err != nil {
		t.Error(err)
	}
}

func TestMintingNeverLowersTheSharePrice(t *testing.T) {
	t.Parallel()
	checkProperty(t, func(p, v, s uint64, shift uint8) bool {
		paid, value, shares := amountOf(p>>(shift%64)), amountOf(v>>(shift%50)), amountOf(s)
		minted, err := contract.MintShares(paid, shares, value)
		before := pot{value.Big(), shares.Big()}
		after := pot{sum(value, paid), sum(shares, minted)}
		oneMore := pot{after.value, new(big.Int).Add(after.shares, big.NewInt(1))}
		return err == nil && after.isWorthAtLeastPerShare(before) &&
			!oneMore.isWorthAtLeastPerShare(before)
	})
}

func TestASliceNeverTakesMoreThanItsShare(t *testing.T) {
	t.Parallel()
	checkProperty(t, func(h, s, rest uint64) bool {
		holding, shares := amountOf(h), amountOf(s)
		total := shares.Add(amountOf(rest))
		slice, err := contract.SliceOf(holding, shares, total)
		left := pot{holding.Sub(slice).Big(), total.Sub(shares).Big()}
		whole, wholeErr := contract.SliceOf(holding, total, total)
		return err == nil && left.isWorthAtLeastPerShare(pot{holding.Big(), total.Big()}) &&
			wholeErr == nil && whole.Cmp(holding) == 0
	})
}

func TestBurningForAPayoutNeverLowersTheSharePrice(t *testing.T) {
	t.Parallel()
	checkProperty(t, func(p, rest, s uint64) bool {
		payout := amountOf(p)
		value, shares := payout.Add(amountOf(rest)), amountOf(s)
		burned, err := contract.SharesToBurn(payout, shares, value)
		left := pot{value.Sub(payout).Big(), shares.Sub(burned).Big()}
		return err == nil && burned.Cmp(shares) <= 0 && left.isWorthAtLeastPerShare(pot{value.Big(), shares.Big()})
	})
}

func TestShareMathAtTheEdges(t *testing.T) {
	t.Parallel()
	seven, three, zero := contract.NewAmount(7), contract.NewAmount(3), contract.Amount{}
	first, err := contract.MintShares(seven, zero, zero)
	if err != nil || first.Cmp(seven) != 0 {
		t.Errorf("the first fund minted %s, %v", first, err)
	}
	if _, err := contract.MintShares(seven, three, zero); errs.CodeOf(err) != contract.PotValueZero {
		t.Errorf("a worthless pot minted: %v", err)
	}
	if _, err := contract.SliceOf(seven, seven, three); err == nil {
		t.Error("a slice was larger than the pot")
	}
	dust, err := contract.MintShares(contract.NewAmount(1), three, seven)
	if err != nil || !dust.IsZero() {
		t.Errorf("dust minted %s, %v", dust, err)
	}
	if _, err := contract.ParseAmount("1.5"); err == nil {
		t.Error("a fraction of a base unit was accepted")
	}
}
