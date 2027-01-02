package domain_test

import (
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/domain"
)

func splitDay() time.Time { return time.Date(2027, 1, 4, 15, 0, 0, 0, time.UTC) }

func multipliers(current, next int64, in time.Duration) domain.Multipliers {
	m := domain.Multipliers{Current: contract.Multiplier{Num: current, Den: 1}}
	if next != 0 {
		m.Next = contract.NextMultiplier{Multiplier: contract.Multiplier{Num: next, Den: 1}, At: splitDay().Add(in)}
	}
	return m
}

func inForce(m domain.Multipliers, at time.Time) contract.Multiplier {
	return contract.Asset{Multiplier: m.Current, NextMultiplier: m.Next}.SharesPerToken(at)
}

func TestTheStoredMultipliersKeepTheLastSwitch(t *testing.T) {
	t.Parallel()
	const hour, day = time.Hour, 24 * time.Hour
	for name, c := range map[string]struct {
		stored, listed, want domain.Multipliers
		priced               time.Duration
	}{
		"a dropped announcement":             {stored: multipliers(1, 10, -hour), listed: multipliers(10, 0, 0), want: multipliers(1, 10, -hour)},
		"an unannounced split":               {stored: multipliers(1, 0, 0), listed: multipliers(10, 0, 0), want: multipliers(1, 10, 0)},
		"a split before its announced time":  {stored: multipliers(1, 10, hour), listed: multipliers(10, 0, 0), want: multipliers(1, 10, 0)},
		"a second unannounced split":         {stored: multipliers(1, 10, -hour), listed: multipliers(30, 0, 0), want: multipliers(10, 30, 0)},
		"a switch the list dates itself":     {stored: multipliers(1, 0, 0), listed: multipliers(1, 10, -hour), want: multipliers(1, 10, -hour)},
		"an old switch listed again":         {stored: multipliers(10, 30, -hour), listed: multipliers(1, 10, -2*hour), want: multipliers(30, 10, 0)},
		"a switch listed as already over":    {stored: multipliers(1, 0, 0), listed: multipliers(10, 10, -hour), want: multipliers(1, 10, 0)},
		"a new announcement":                 {stored: multipliers(1, 0, 0), listed: multipliers(1, 10, day), want: multipliers(1, 10, day)},
		"a moved announcement":               {stored: multipliers(1, 10, hour), listed: multipliers(1, 10, day), want: multipliers(1, 10, day)},
		"a withdrawn announcement":           {stored: multipliers(1, 10, hour), listed: multipliers(1, 0, 0), want: multipliers(1, 0, 0)},
		"an announcement once repriced":      {stored: multipliers(1, 10, -hour), listed: multipliers(10, 30, day), want: multipliers(10, 30, day)},
		"an announcement before a new price": {stored: multipliers(1, 10, -hour), listed: multipliers(10, 30, day), priced: -2 * hour, want: multipliers(1, 10, -hour)},
		"a switch due before the next sync":  {stored: multipliers(1, 10, -hour), listed: multipliers(10, 30, hour), priced: -2 * hour, want: multipliers(10, 30, hour)},
		"a split and a distant announcement": {stored: multipliers(1, 0, 0), listed: multipliers(10, 30, day), want: multipliers(1, 10, 0)},
		"a split and a switch due soon":      {stored: multipliers(1, 0, 0), listed: multipliers(10, 30, hour), want: multipliers(10, 30, hour)},
	} {
		if got := c.stored.Update(c.listed, splitDay(), splitDay().Add(c.priced)); got != c.want {
			t.Errorf("%s: stored %+v, want %+v", name, got, c.want)
		}
	}
}

func everyMultipliers() []domain.Multipliers {
	values := []int64{1, 10, 30}
	all := make([]domain.Multipliers, 0, 48)
	for _, current := range values {
		all = append(all, multipliers(current, 0, 0))
		for _, next := range values {
			for _, in := range []time.Duration{-time.Hour, -time.Minute, time.Minute, time.Hour, 24 * time.Hour} {
				all = append(all, multipliers(current, next, in))
			}
		}
	}
	return all
}

func TestEveryUpdateUsesTheListedMultiplierNowAndKeepsTheOneBefore(t *testing.T) {
	t.Parallel()
	now := splitDay()
	justBefore := now.Add(-time.Nanosecond)
	for _, stored := range everyMultipliers() {
		for _, listed := range everyMultipliers() {
			got := stored.Update(listed, now, justBefore)
			if inForce(got, now) != inForce(listed, now) {
				t.Errorf("%+v then %+v stored %+v, whose multiplier now is not the listed one", stored, listed, got)
			}
			isDated := listed.Next.Den != 0 && listed.Next.At.Before(now.Add(2*time.Hour))
			if !isDated && inForce(got, justBefore) != inForce(stored, justBefore) {
				t.Errorf("%+v then %+v stored %+v, which lost the multiplier before now", stored, listed, got)
			}
			if again := got.Update(listed, now, justBefore); again != got {
				t.Errorf("%+v then %+v twice stored %+v, then %+v", stored, listed, got, again)
			}
		}
	}
}
