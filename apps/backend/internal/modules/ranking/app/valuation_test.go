package app_test

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func TestFlow19ListsNoOutcomeWithoutATest(t *testing.T) {
	t.Parallel()
	flow, err := os.ReadFile("../../../../../../packages/flows/backend/19.tsv")
	must(t, err)
	if !strings.Contains(string(flow), "\tok;PricesStale;ConservationBroken;crash:before-commit\t") {
		t.Fatalf("the outcomes of flow 19 changed: %s", flow)
	}
}

func TestFlow19OKAReplayedMinuteNeitherMovesAPointNorHintsTwice(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	minute := w.now.Truncate(time.Minute)
	w.valueAt(minute)
	w.fund(pot, ana, 5*dollar, 5*dollar)
	w.valueAt(minute.Add(59 * time.Second))
	w.requirePoints(pot, "10000000/10000000/1")
	w.requireSnapshots(1)
	w.valueAt(minute.Add(time.Minute))
	w.requirePoints(pot, "10000000/10000000/1", "15000000/15000000/2")
	w.requireSnapshots(2)
}

func TestTwoReplicasInOneMinuteWriteOneSnapshot(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := w.jobs.RunValuation(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.requirePoints(pot, "10000000/10000000/1")
	w.requireSnapshots(1)
}

func TestFlow19PricesStaleKeepsTheLastGoodBoard(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	stocks, cash := w.newCabal("AAAAAAAA", ana), w.newCabal("BBBBBBBB", ana)
	w.fund(stocks, ana, 60*dollar, 60*dollar)
	w.fund(cash, ana, 10*dollar, 10*dollar)
	w.buy(stocks, ana, 60*dollar, 3*token)
	now := w.now
	for name, set := range map[string]func(){
		"older than five minutes": func() { w.price(20*dollar, now.Add(-5*time.Minute-time.Second)) },
		"missing":                 func() { delete(w.prices, w.asset.ID) },
	} {
		set()
		if err := w.jobs.RunValuation(t.Context()); errs.CodeOf(err) != contract.PricesStale || !errs.IsRetryable(err) {
			t.Fatalf("a price %s: %v", name, err)
		}
	}
	w.requirePoints(cash)
	w.requireSnapshots(0)
	w.price(20*dollar, now.Add(-5*time.Minute))
	must(t, w.jobs.RunValuation(t.Context()))
	w.requirePoints(stocks, "60000000/60000000/2")
}

func TestAPotIsNotUndervaluedWhenATokenStandsForSeveralShares(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 60*dollar, 60*dollar)
	w.buy(pot, ana, 60*dollar, 3*token)
	now := w.now
	w.asset.Multiplier = market.Multiplier{Num: 3, Den: 2}
	w.asset.NextMultiplier = market.NextMultiplier{Multiplier: market.Multiplier{Num: 3, Den: 1}, At: now}
	w.price(20*dollar, now)
	w.valueAt(now.Add(-time.Minute))
	w.price(10*dollar, now)
	w.valueAt(now)
	w.requirePoints(pot, "90000000/60000000/2", "90000000/60000000/2")
}

func TestAPriceFromBeforeASplitIsNotMultipliedByTheNewShareCount(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 60*dollar, 60*dollar)
	w.buy(pot, ana, 60*dollar, 3*token)
	w.asset.NextMultiplier = market.NextMultiplier{Multiplier: market.Multiplier{Num: 2, Den: 1}, At: w.now}
	w.price(20*dollar, w.now.Add(-time.Second))
	if err := w.jobs.RunValuation(t.Context()); errs.CodeOf(err) != contract.PricesStale {
		t.Fatalf("the run ended with %v", err)
	}
	w.requirePoints(pot)
}

func TestAPotThatSoldAStockDoesNotNeedItsPriceAnyMore(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 60*dollar, 60*dollar)
	w.buy(pot, ana, 60*dollar, 3*token)
	w.sell(pot, ana, 60*dollar, 3*token)
	must(t, w.jobs.RunValuation(t.Context()))
	w.requirePoints(pot, "60000000/60000000/3")
}

func TestFlow19ConservationBrokenSkipsOnlyThatPotAndAlerts(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	broken, healthy := w.newCabal("AAAAAAAA", ana), w.newCabal("BBBBBBBB", ana)
	w.fund(broken, ana, 10*dollar, 10*dollar)
	w.fund(healthy, ana, 10*dollar, 10*dollar)
	w.exec(`UPDATE balances SET amount = amount - 1 WHERE account = 'shares' AND asset = $1`, ledger.SharesOf(broken))
	if err := w.jobs.RunValuation(t.Context()); errs.CodeOf(err) != contract.ConservationBroken {
		t.Fatalf("the run ended with %v", err)
	}
	w.requirePoints(broken)
	w.requirePoints(healthy, "10000000/10000000/1")
	w.requireCabals(domain.All, "1 BBBBBBBB 10000000 0 0")
	for _, want := range []string{
		`"level":"ERROR"`, broken.String(), `"member_shares":"9999999"`, `"total_shares":"10000000"`,
	} {
		if !strings.Contains(w.log.String(), want) {
			t.Errorf("the alert lacks %s: %s", want, w.log)
		}
	}
}

func TestMemberValuesNeverAddUpToMoreThanThePot(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat := w.newUser("ana"), w.newUser("ben"), w.newUser("cat")
	pot := w.newCabal("AAAAAAAA", ana, ben, cat)
	for _, member := range []uuid.UUID{ana, ben, cat} {
		w.fund(pot, member, dollar, dollar)
	}
	w.buy(pot, ana, 2*dollar, 7)
	w.price(33_333_333, w.now)
	must(t, w.jobs.RunValuation(t.Context()))
	w.requirePoints(pot, "1000002/3000000/4")
	w.price(50_000_000, w.now)
	w.valueAt(w.now.Add(time.Minute))
	var pots, members int64
	must(t, w.uow.QueryRow(t.Context(), `SELECT
		sum(value) FILTER (WHERE subject_kind = 'cabal')::bigint, sum(value) FILTER (WHERE subject_kind = 'member')::bigint
		FROM leaderboard WHERE range = 'ALL'`).Scan(&pots, &members))
	if pots != 1_000_003 || members != 1_000_002 {
		t.Fatalf("the pot holds %d and its members %d", pots, members)
	}
}

func TestAClosedPotStopsCountingTowardItsOldMembers(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	now := w.now
	w.valueAt(now.Add(-2 * time.Minute))
	w.cashOut(pot, ana, 10*dollar, 10*dollar)
	w.exec(
		`UPDATE cabals SET status = 'closed', banned_at = $2, wind_down_started_at = $2, closed_at = $2 WHERE id = $1`,
		pot,
		now.Add(-time.Minute),
	)
	w.valueAt(now)
	w.requirePeople(ana, domain.All, false, "1 ana 0 0 0")
	w.valueAt(now.Add(2 * time.Hour))
	if got := len(w.points(pot)); got != 2 {
		t.Fatalf("a pot closed for two hours still gets points: %d", got)
	}
}

func TestHintsReachTheBoardAndEachCabalAndAFailedPublishIsRetried(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	pot := w.newCabal("AAAAAAAA", ana)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	must(t, w.jobs.RunValuation(t.Context()))
	var envelope events.Envelope
	must(t, w.uow.QueryRow(t.Context(), `SELECT id, type, version, payload FROM events`).
		Scan(&envelope.ID, &envelope.Type, &envelope.Version, &envelope.Payload))
	channel := "cabal:" + pot.String()
	w.published.failOn = channel
	if err := w.jobs.Hints(t.Context(), envelope); !errs.IsRetryable(err) {
		t.Fatalf("a failed publish ended with %v", err)
	}
	w.published.failOn, w.published.channels = "", nil
	must(t, w.jobs.Hints(t.Context(), envelope))
	if got := fmt.Sprint(w.published.channels); got != "[leaderboard "+channel+"]" {
		t.Fatalf("published to %s", got)
	}
}
