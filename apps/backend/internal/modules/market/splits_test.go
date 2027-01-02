package market_test

import (
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

func TestAPriceFromBeforeASplitKeepsTheOldMultiplier(t *testing.T) {
	t.Parallel()
	for name, isAnnounced := range map[string]bool{"announced": true, "unannounced": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			one, ten := contract.Multiplier{Num: 1, Den: 1}, contract.Multiplier{Num: 10, Den: 1}
			apple := token("AAPLx", "apple")
			if isAnnounced {
				apple.NextMultiplier = contract.NextMultiplier{Multiplier: ten, At: w.now.Add(90 * time.Second)}
				w.xstocks.tokens = []app.Token{apple}
				w.must(w.sync(t.Context()))
			}
			w.sampleApple(100)
			oldPrice := w.latest(w.asset("AAPLx").ID)

			w.now = w.now.Add(time.Minute)
			apple.Multiplier, apple.NextMultiplier = ten, contract.NextMultiplier{}
			w.xstocks.tokens = []app.Token{apple}
			for range 2 {
				w.must(w.sync(t.Context()))
				asset := w.asset("AAPLx")
				if got := asset.SharesPerToken(oldPrice.At); got != one {
					t.Errorf("a price from before the split counts %+v shares a token, want 1", got)
				}
				if got := asset.SharesPerToken(w.now); got != ten {
					t.Errorf("a token is %+v shares after the split, want 10", got)
				}
				w.now = w.now.Add(time.Hour)
			}
		})
	}
}

func TestANewAnnouncementWaitsWhileTheLatestPriceIsFromBeforeTheSplit(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.sampleApple(100)
	oldPrice := w.latest(w.asset("AAPLx").ID)
	w.now = w.now.Add(time.Minute)
	apple := token("AAPLx", "apple")
	apple.Multiplier.Num = 10
	w.xstocks.tokens = []app.Token{apple}
	w.must(w.sync(t.Context()))

	w.now = w.now.Add(time.Hour)
	apple.NextMultiplier = contract.NextMultiplier{
		Multiplier: contract.Multiplier{Num: 30, Den: 1}, At: w.now.Add(24 * time.Hour),
	}
	w.xstocks.tokens = []app.Token{apple}
	w.must(w.sync(t.Context()))
	if got := w.asset("AAPLx").SharesPerToken(oldPrice.At).Num; got != 1 {
		t.Errorf("the latest price counts %d shares a token, want 1", got)
	}
	w.sampleApple(10)
	w.must(w.sync(t.Context()))
	if got := w.asset("AAPLx").SharesPerToken(apple.NextMultiplier.At).Num; got != 30 {
		t.Errorf("the announced split counts %d shares a token, want 30", got)
	}
}

func TestASyncWaitsForTheOneBeforeItAndKeepsItsSwitch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	apple := token("AAPLx", "apple")
	apple.Multiplier.Num = 10
	w.xstocks.tokens = []app.Token{apple}
	synced := make(chan error, 1)
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if _, err := tx.Exec(
			t.Context(),
			`SELECT pg_advisory_xact_lock(hashtextextended('market.catalog', 0))`,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(t.Context(), `UPDATE assets SET ui_multiplier_num = 5, ui_multiplier_next_num = 10,
			ui_multiplier_next_den = 1, ui_multiplier_next_at = $1 WHERE mint = 'apple'`, w.now.Add(-time.Minute)); err != nil {
			return err
		}
		go func() { synced <- w.sync(t.Context()) }()
		_, err := tx.Exec(t.Context(), `SELECT pg_sleep(0.2)`)
		return err
	}))
	w.must(<-synced)
	if got := w.asset("AAPLx").SharesPerToken(w.now.Add(-time.Hour)).Num; got != 5 {
		t.Errorf("an old price counts %d shares a token, want 5 from the sync before", got)
	}
}
