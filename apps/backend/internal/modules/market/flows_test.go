package market_test

import (
	"context"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	countPoints = `SELECT count(*) FROM value_points`
	countTicks  = `SELECT count(*) FROM events WHERE type = 'price.tick'`
)

func TestFlow18EveryOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "18", map[string]func(w *world) error{
		"ok": func(w *world) error {
			err := w.sample(w.t.Context())
			w.requireCount(2, countPoints)
			w.requireCount(1, countTicks)
			requireMicros(w.t, w.latest(w.asset("TSLAx").ID).MicrosPerShare, 200*dollar)
			return err
		},
		"JupiterUnavailable": func(w *world) error {
			w.jupiter.SetDown(true)
			err := w.sample(w.t.Context())
			w.requireCount(0, countPoints)
			w.requireCount(0, countTicks)
			return err
		},
		"UpstreamTimeout": func(w *world) error {
			w.jupiter.Hang()
			ctx, cancel := context.WithTimeout(w.t.Context(), 200*time.Millisecond)
			defer cancel()
			err := w.sample(ctx)
			w.requireCount(0, countPoints)
			return err
		},
	})
}

func TestFlow49EveryOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "49", map[string]func(w *world) error{
		"ok": func(w *world) error {
			renamed := token("AAPLx", "apple")
			renamed.DisplayName, renamed.Volume24h = "Apple", big.NewInt(5*dollar)
			w.xstocks.tokens = []app.Token{renamed, token("NVDAx", "nvidia")}
			tesla := w.asset("TSLAx").ID
			err := w.sync(w.t.Context())
			if got := w.asset("AAPLx"); got.DisplayName != "Apple" || got.Tradability != contract.Tradable {
				w.t.Errorf("the relisted stock is %+v", got)
			}
			if got := w.asset("NVDAx").Tradability; got != contract.Untradable {
				w.t.Errorf("a stock no operator verified is %s", got)
			}
			if got, err := w.module.Assets.Tradable(
				w.t.Context(),
				w.uow,
				tesla,
			); got != contract.Untradable ||
				err != nil {
				w.t.Errorf("a stock off the list is %s, %v", got, err)
			}
			w.requireCount(
				1,
				`SELECT count(*) FROM assets WHERE volume_24h_micros = 5000000 AND volume_as_of IS NOT NULL`,
			)
			return err
		},
		"UpstreamUnavailable": func(w *world) error {
			w.xstocks.isDown = true
			err := w.sync(w.t.Context())
			w.requireCount(2, `SELECT count(*) FROM assets WHERE issuer_tradable`)
			return err
		},
	})
}

func TestFlow50EveryOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "50", map[string]func(w *world) error{
		"ok": func(w *world) error {
			w.gecko.LimitNext(2)
			w.setHistory("apple", 400)
			err := w.module.BackfillPrices(w.t.Context(), "AAPLx")
			w.requireCount(400, countPoints)
			if w.pauses != 2 {
				w.t.Errorf("waited %d times for the limit, want 2", w.pauses)
			}
			return err
		},
		"AssetNotFound": func(w *world) error { return w.module.BackfillPrices(w.t.Context(), "NOPEx") },
		"RateLimited": func(w *world) error {
			w.gecko.LimitNext(1000)
			return w.module.BackfillPrices(w.t.Context(), "AAPLx")
		},
		"UpstreamUnavailable": func(w *world) error {
			w.gecko.GoDown()
			return w.module.BackfillPrices(w.t.Context(), "")
		},
	})
}

func (w *world) setHistory(mint string, days int) {
	prices := make([]coingecko.DailyPrice, days)
	for i := range prices {
		prices[i] = coingecko.DailyPrice{At: w.now.AddDate(0, 0, -1-i), MicrosPerShare: int64(50*dollar + i)}
	}
	w.gecko.Set(mint, prices...)
}

func TestEachStockPostsOneUpAndOneDownMoveADay(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for _, dollars := range []int64{100, 104, 105, 102, 110, 95, 99, 90} {
		w.sampleApple(dollars)
	}
	w.requireMoves("2027-01-04 up 500", "2027-01-04 down -500")
}

func TestTheDayAndItsMovesRestartAtEasternMidnight(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.now = time.Date(2027, 1, 5, 4, 57, 0, 0, time.UTC)
	w.sampleApple(100)
	w.sampleApple(106)
	w.sampleApple(106)
	w.sampleApple(112)
	w.requireMoves("2027-01-04 up 600", "2027-01-05 up 566")
}

func TestTwoWorkersInOneMinuteWriteItOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.sampleApple(100)
	w.now = w.now.Add(time.Minute)
	w.jupiter.Set("apple", 110*dollar)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := w.sample(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.requireCount(4, countPoints)
	w.requireCount(2, countTicks)
	w.requireMoves("2027-01-04 up 1000")
}

func TestWorkersInNeighbouringMinutesPostOneMove(t *testing.T) {
	t.Parallel()
	w := newWorldOn(t, testkit.FreshDB(t))
	w.exec(`CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_sleep(0.3); RETURN NEW; END $$`)
	w.exec(`CREATE TRIGGER slow BEFORE INSERT ON events FOR EACH ROW
		WHEN (NEW.type = 'asset.price_moved') EXECUTE FUNCTION slow()`)
	w.sampleApple(100)
	w.jupiter.Set("apple", 110*dollar)
	var wg sync.WaitGroup
	for i := range 4 {
		minute := w.now.Add(time.Duration(i+1) * time.Minute)
		wg.Go(func() {
			worker := w.moduleAt(func() time.Time { return minute })
			if err := worker.Pollers["market.prices"].Run(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.requireMoves("2027-01-04 up 1000")
}

func TestAMinuteCommittedLateDoesNotRepeatTheMove(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.sampleApple(100)
	w.now = w.now.Add(time.Minute)
	w.sampleApple(110)
	w.now = w.now.Add(-2 * time.Minute)
	w.sampleApple(110)
	w.requireCount(6, countPoints)
	w.requireMoves("2027-01-04 up 1000")
}

func TestABadRowDoesNotBlockTheRestOfTheCatalog(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	halfSplit, noMultiplier := token("HALFx", "half"), token("ZEROx", "zero")
	halfSplit.NextMultiplier.Num = 10
	noMultiplier.Multiplier = contract.Multiplier{}
	w.xstocks.tokens = []app.Token{
		token("AAPLx", "apple"), token("AAPLx", "apple"), token("AAPLx", "copycat"), halfSplit, noMultiplier,
		token("NVDAx", "nvidia"),
	}
	w.must(w.sync(t.Context()))
	w.requireCount(2, `SELECT count(*) FROM assets WHERE issuer_tradable AND mint IN ('apple', 'nvidia')`)
	w.requireCount(3, `SELECT count(*) FROM assets`)
}

func TestAStockEnabledMidMinuteDoesNotRepeatAnotherStocksMove(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.exec(`UPDATE assets SET enabled = false WHERE mint = 'tesla'`)
	w.sampleApple(100)
	w.sampleApple(110)
	w.exec(`UPDATE assets SET enabled = true`)
	w.must(w.sample(t.Context()))
	w.requireCount(3, countPoints)
	w.requireMoves("2027-01-04 up 1000")
}

func TestAMissingOrZeroPriceIsNotRecordedAsWorthless(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.jupiter.Set("apple", 0)
	w.must(w.sample(t.Context()))
	if got := w.latest(w.asset("AAPLx").ID); got.MicrosPerShare != nil {
		t.Fatalf("an unpriced stock is worth %v", got.MicrosPerShare)
	}
	w.requireCount(1, countPoints)
}

func TestAnEmptyListDoesNotDelistEveryStock(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.xstocks.tokens = nil
	if err := w.sync(t.Context()); errs.CodeOf(err) != contract.UpstreamUnavailable {
		t.Fatalf("ended with %v", err)
	}
	w.requireCount(2, `SELECT count(*) FROM assets WHERE issuer_tradable`)
}

func TestTwoStocksMaySwapSymbolsInOneSync(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	apple := w.asset("AAPLx").ID
	w.xstocks.tokens = []app.Token{token("TSLAx", "apple"), token("AAPLx", "tesla")}
	w.must(w.sync(t.Context()))
	if got := w.asset("TSLAx").ID; got != apple {
		t.Fatalf("TSLAx is %s, want the renamed stock %s", got, apple)
	}
}

func TestASyncKeepsTheOperatorsPauseAndVerification(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.exec(`UPDATE assets SET tradable_override = false WHERE mint = 'apple'`)
	w.must(w.sync(t.Context()))
	if got := w.asset("AAPLx").Tradability; got != contract.Paused {
		t.Errorf("the paused stock is %s", got)
	}
	if got := w.asset("TSLAx").Tradability; got != contract.Tradable {
		t.Errorf("the verified stock is %s", got)
	}
}

func TestAScheduledSplitAppliesAtItsTime(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	split := token("AAPLx", "apple")
	split.NextMultiplier = contract.NextMultiplier{
		Multiplier: contract.Multiplier{Num: 10, Den: 1}, At: w.now.Add(time.Hour),
	}
	w.xstocks.tokens = []app.Token{split}
	w.must(w.sync(t.Context()))
	got := w.asset("AAPLx")
	before, after := got.SharesPerToken(w.now), got.SharesPerToken(w.now.Add(time.Hour))
	if before.Num != 1 || after.Num != 10 {
		t.Fatalf("one token is %d shares before the split and %d after", before.Num, after.Num)
	}
}

func TestBackfillNeverTouchesTodayOrALiveSample(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.must(w.sample(t.Context()))
	w.gecko.Set("apple",
		coingecko.DailyPrice{At: w.now.Truncate(time.Minute), MicrosPerShare: 1},
		coingecko.DailyPrice{At: w.now.Add(-time.Hour), MicrosPerShare: 1},
		coingecko.DailyPrice{At: w.now.AddDate(0, 0, -1), MicrosPerShare: 90 * dollar})
	w.must(w.module.BackfillPrices(t.Context(), ""))
	w.must(w.module.BackfillPrices(t.Context(), ""))
	w.requireCount(3, countPoints)
	requireMicros(t, w.latest(w.asset("AAPLx").ID).MicrosPerShare, 100*dollar)
	w.sampleApple(101)
	w.requireMoves()
}
