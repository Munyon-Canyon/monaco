package domain

import (
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
)

const announcementIsDueWithin = 2 * time.Hour

type Multipliers struct {
	Current contract.Multiplier
	Next    contract.NextMultiplier
}

func (m Multipliers) at(t time.Time) contract.Multiplier {
	return contract.Asset{Multiplier: m.Current, NextMultiplier: m.Next}.SharesPerToken(t)
}

func (m Multipliers) hasSwitchedBy(t time.Time) bool {
	return m.Next.Den != 0 && m.Next.Multiplier != m.Current && !t.Before(m.Next.At)
}

func (m Multipliers) Update(listed Multipliers, now, pricedAt time.Time) Multipliers {
	before, after := m.at(now), listed.at(now)
	hasSwitched, isChanged := m.hasSwitchedBy(now), before != after
	isOlderSwitch := hasSwitched && listed.Next.At.Before(m.Next.At)
	isAnnouncing := listed.Next.At.After(now)
	isDueSoon := isAnnouncing && listed.Next.At.Before(now.Add(announcementIsDueWithin))
	switch {
	case listed.hasSwitchedBy(now) && !isOlderSwitch, isDueSoon:
		return listed
	case isChanged:
		return Multipliers{Current: before, Next: contract.NextMultiplier{Multiplier: after, At: now}}
	case hasSwitched && (!isAnnouncing || pricedAt.Before(m.Next.At)):
		return m
	}
	return listed
}
