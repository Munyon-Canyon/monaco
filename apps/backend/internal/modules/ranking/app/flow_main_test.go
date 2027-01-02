package app_test

import (
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
)

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	pot := w.newCabal("AAAAAAAA", ana, ben)
	w.fund(pot, ana, 100*dollar, 100*dollar)
	w.buy(pot, ana, 60*dollar, 3*token)
	w.price(20*dollar, w.now)
	now := w.now
	w.valueAt(now.Add(-2 * time.Hour))
	w.price(30*dollar, now)
	w.fund(pot, ben, 65*dollar, 50*dollar)
	w.valueAt(now)
	w.requirePoints(pot, "100000000/100000000/2", "195000000/150000000/3")
	w.requireSnapshots(2)

	w.requireCabals(domain.All, "1 AAAAAAAA 195000000 30000000 1818")
	ranks := []string{"1 ana 130000000 30000000 3000", "2 ben 65000000 0 0"}
	w.requirePeople(ana, domain.Hour, false, ranks...)
	w.requireMembers(ben, pot, domain.All, ranks...)

	cabalValue, err := app.Values{}.CabalValue(t.Context(), w.uow, pot)
	must(t, err)
	personValue, err := app.Values{}.PersonValue(t.Context(), w.uow, ana)
	must(t, err)
	if cabalValue.Int64() != 195*dollar || personValue.Int64() != 130*dollar {
		t.Fatalf("the headers show %s for the pot and %s for ana", cabalValue, personValue)
	}
}
