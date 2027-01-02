package domain_test

import (
	"math/big"
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
)

func TestAMoveJustUnderFivePercentIsNotBig(t *testing.T) {
	t.Parallel()
	for price, want := range map[int64]contract.Direction{
		1_049_999: "", 1_050_000: contract.Up, 950_001: "", 950_000: contract.Down,
	} {
		if got := domain.MoveSince(big.NewInt(1_000_000), big.NewInt(price)); got.Direction != want {
			t.Errorf("a move to %d is %q, want %q", price, got.Direction, want)
		}
	}
}

func TestAnOverrideBeatsTheIssuerOnlyUpwards(t *testing.T) {
	t.Parallel()
	for listing, want := range map[domain.Listing]contract.Tradability{
		{IsEnabled: true, IsIssuerTradable: true}:                    contract.Tradable,
		{IsIssuerTradable: true}:                                     contract.Untradable,
		{IsEnabled: true}:                                            contract.Untradable,
		{IsEnabled: true, IsIssuerTradable: true, HasOverride: true}: contract.Paused,
		{IsEnabled: true, HasOverride: true}:                         contract.Untradable,
		{HasOverride: true, Override: true}:                          contract.Tradable,
	} {
		if got := listing.Tradability(); got != want {
			t.Errorf("%+v is %s, want %s", listing, got, want)
		}
	}
}

func TestTheDayStartsAtEasternMidnightOnBothSidesOfAClockChange(t *testing.T) {
	t.Parallel()
	for at, want := range map[string]string{
		"2027-03-14T04:59:00Z": "2027-03-13T05:00:00Z",
		"2027-03-14T20:00:00Z": "2027-03-14T05:00:00Z",
		"2027-03-15T04:00:00Z": "2027-03-15T04:00:00Z",
	} {
		moment, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		got, err := domain.TradingDayStart(moment)
		if err != nil || got.UTC().Format(time.RFC3339) != want {
			t.Errorf("the day of %s starts at %s, %v, want %s", at, got.UTC(), err, want)
		}
	}
}
