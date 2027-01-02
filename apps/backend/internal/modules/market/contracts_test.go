package market_test

import (
	"maps"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestAnUnknownStockIsNotReportedUntradable(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if _, err := w.module.Assets.Tradable(t.Context(), w.uow, uuid.Nil); errs.CodeOf(err) != contract.AssetNotFound {
		t.Fatalf("ended with %v", err)
	}
}

func TestAHeldStockIsFoundByMintAfterItIsDelisted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	apple, tesla := w.asset("AAPLx"), w.asset("TSLAx")
	w.xstocks.tokens = []app.Token{token("AAPLx", "apple")}
	w.must(w.sync(t.Context()))
	tesla.Tradability = contract.Untradable
	got, err := w.module.Catalog.ByMint(t.Context(), w.uow, []string{"apple", "tesla", "unknown"})
	w.must(err)
	if want := map[string]contract.Asset{"apple": apple, "tesla": tesla}; !maps.Equal(got, want) {
		t.Fatalf("found %+v, want %+v", got, want)
	}
}

func TestLatestCarriesTheSampleTimeSoAStalePriceCanBeRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.must(w.sample(t.Context()))
	sampledAt := w.now.Truncate(time.Minute)
	w.now = w.now.Add(time.Hour)
	if got := w.latest(w.asset("AAPLx").ID); !got.At.Equal(sampledAt) {
		t.Fatalf("the price is from %s, want %s", got.At, sampledAt)
	}
}

func TestAChartHoldsOnlyItsRangeAndItsSubject(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.setHistory("apple", 60)
	w.must(w.module.BackfillPrices(t.Context(), "AAPLx"))
	w.must(w.sample(t.Context()))
	apple := contract.Subject{Kind: contract.AssetSubject, ID: w.asset("AAPLx").ID}
	for window, want := range map[contract.Range]int{
		contract.Hour: 1, contract.Day: 2, contract.Week: 8, contract.Month: 31, contract.All: 61,
	} {
		points, err := w.module.History.Series(t.Context(), w.uow, apple, window)
		if err != nil || len(points) != want {
			t.Errorf("%s holds %d points, %v, want %d", window, len(points), err, want)
			continue
		}
		requireMicros(t, points[len(points)-1].Micros, 100*dollar)
	}
	if _, err := w.module.History.Series(t.Context(), w.uow, apple, "2Y"); errs.CodeOf(err) != errs.InvalidInput {
		t.Errorf("an unknown range ended with %v", err)
	}
}

func TestAPotValueAppendedTwiceKeepsTheFirst(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	pot := contract.Subject{Kind: contract.CabalSubject, ID: w.asset("AAPLx").ID}
	huge, _ := new(big.Int).SetString("90000000000000000000000000000", 10)
	for _, micros := range []*big.Int{huge, big.NewInt(1)} {
		w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
			return w.module.History.Append(t.Context(), tx, w.now, []contract.CabalPoint{
				{CabalID: pot.ID, PotMicros: micros, TotalShares: huge, CabalSeq: 7},
			})
		}))
	}
	points, err := w.module.History.Series(t.Context(), w.uow, pot, contract.Hour)
	w.must(err)
	if len(points) != 1 || points[0].Micros.Cmp(huge) != 0 {
		t.Fatalf("the pot's history is %+v", points)
	}
}
