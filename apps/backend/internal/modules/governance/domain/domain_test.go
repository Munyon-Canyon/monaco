package domain_test

import (
	"math/big"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestAMajorityIsMoreThanHalf(t *testing.T) {
	t.Parallel()
	for voters, want := range map[int32]int32{1: 1, 2: 2, 3: 2, 4: 3, 5: 3} {
		if got := domain.ThresholdVotes(voters, false); got != want {
			t.Errorf("%d voters need %d yes votes, want %d", voters, got, want)
		}
	}
	if got := domain.ThresholdVotes(4, true); got != 4 {
		t.Errorf("4 unanimous voters need %d yes votes", got)
	}
}

func TestAVoteFailsOnlyOnceTheThresholdIsOutOfReach(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		yes, uncast, threshold int32
		want                   contract.Status
	}{
		{1, 2, 3, contract.Open},
		{1, 1, 3, contract.Failed},
		{3, 0, 3, contract.Passed},
		{2, 1, 2, contract.Passed},
	} {
		if got := domain.Verdict(c.yes, c.uncast, c.threshold); got != c.want {
			t.Errorf("%+v is %s", c, got)
		}
	}
}

func TestTheTradeCapIsExactAndDoesNotOverflow(t *testing.T) {
	t.Parallel()
	const huge = int64(1) << 62
	trade := domain.Trade{
		Side: contract.Buy, Amount: huge / 4, Available: big.NewInt(huge), ValueMicros: big.NewInt(huge / 4),
		PotMicros: big.NewInt(huge), MaxTradeBps: 2500,
	}
	if err := trade.Check(); err != nil {
		t.Fatalf("a trade at the cap is refused: %v", err)
	}
	trade.ValueMicros.Add(trade.ValueMicros, big.NewInt(1))
	if err := trade.Check(); errs.CodeOf(err) != contract.OverTradeCap {
		t.Fatalf("one micro over the cap got %v", err)
	}
	split := domain.Mark{MicrosPerShare: big.NewInt(200_000_000), Decimals: 8, SharesNum: 3, SharesDen: 2}
	if got := split.Value(250_000_000); got.Int64() != 750_000_000 {
		t.Fatalf("2.5 tokens of 1.5 shares at $200 a share are worth %s micros", got)
	}
}
