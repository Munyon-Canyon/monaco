package domain_test

import (
	"math/big"
	"strings"
	"testing"
	"testing/quick"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
)

func base58(raw [32]byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	value, digit, text := new(big.Int).SetBytes(raw[:]), new(big.Int), ""
	for value.Sign() > 0 {
		value.DivMod(value, big.NewInt(58), digit)
		text = string(alphabet[digit.Int64()]) + text
	}
	for _, b := range raw {
		if b != 0 {
			break
		}
		text = "1" + text
	}
	return text
}

func TestEvery32ByteKeyIsAnAddressAndACutOneIsNot(t *testing.T) {
	t.Parallel()
	if err := quick.Check(func(raw [32]byte, zeros uint8) bool {
		clear(raw[:zeros%4])
		text := base58(raw)
		_, err := domain.ParseAddress(text)
		_, cutErr := domain.ParseAddress(text[:len(text)-2])
		return err == nil && cutErr != nil
	}, nil); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{
		"", "0x52908400098527886E0F7030069857D2E4169EE7", strings.Repeat("1", 31), strings.Repeat("1", 33),
		strings.Repeat("z", 44), " 11111111111111111111111111111111", strings.Repeat("O", 32),
	} {
		if _, err := domain.ParseAddress(bad); err == nil {
			t.Errorf("%q was taken as an address", bad)
		}
	}
}

func TestAUSDCAmountReadsBackAsTheSameMicros(t *testing.T) {
	t.Parallel()
	if err := quick.Check(func(n uint64) bool {
		micros := new(big.Int).SetUint64(n%1_000_000_000_000_000_000 + 1)
		got, err := domain.ParseUSDC(domain.FormatUSDC(micros))
		return err == nil && got.Cmp(micros) == 0
	}, nil); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"0", "0.000000", "-1", "1.1234567", "1e3", "", ".5", "1.", "+1", "1,5"} {
		if got, err := domain.ParseUSDC(bad); err == nil {
			t.Errorf("%q was taken as %s micros", bad, got)
		}
	}
}

func TestDustIsJudgedByValueNotByUnits(t *testing.T) {
	t.Parallel()
	stock := domain.Listing{Decimals: 8, MicrosPerToken: big.NewInt(250_000_000)}
	for name, c := range map[string]struct {
		listing domain.Listing
		units   int64
		want    bool
	}{
		"just under a cent of USDC":  {domain.USDCListing(), 9_999, true},
		"a cent of USDC":             {domain.USDCListing(), 10_000, false},
		"just under a cent of stock": {stock, 3_999, true},
		"a cent of stock":            {stock, 4_000, false},
		"stock with no price yet":    {domain.Listing{Decimals: 8}, 1, false},
	} {
		if got := c.listing.IsDust(big.NewInt(c.units)); got != c.want {
			t.Errorf("%s: dust %v", name, got)
		}
	}
}

func TestMoneyGoesBackOnlyToTheOnePersonWhoSignedItAway(t *testing.T) {
	t.Parallel()
	change := func(owner, mint string, amount int64) domain.TokenChange {
		return domain.TokenChange{TokenAccount: owner + mint, Owner: owner, Mint: mint, Amount: big.NewInt(amount)}
	}
	in := change("pot", "usdc", 100)
	for name, c := range map[string]struct {
		want    string
		signers []string
		changes []domain.TokenChange
	}{
		"one payer": {"ana", []string{"fees", "ana"}, []domain.TokenChange{in, change("ana", "usdc", -100)}},
		"a payer who also lost another mint": {
			"ana", []string{"ana"}, []domain.TokenChange{in, change("ana", "usdc", -100), change("ana", "stock", -7)},
		},
		"a swap that pays the pot out of a pool": {
			"", []string{"ana"}, []domain.TokenChange{in, change("pool", "usdc", -100), change("ana", "stock", -7)},
		},
		"two payers": {
			"", []string{"ana", "ben"}, []domain.TokenChange{in, change("ana", "usdc", -90), change("ben", "usdc", -10)},
		},
		"nobody paid": {"", []string{"ana"}, []domain.TokenChange{in, change("ana", "usdc", 5)}},
	} {
		if got := (domain.Transaction{Signers: c.signers, Changes: c.changes}).SenderOf(in); got != c.want {
			t.Errorf("%s: sender %q, want %q", name, got, c.want)
		}
	}
}
