package app

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	missesPerPerson  = 10
	missesPerAddress = 100
)

type Guesser struct {
	UserID  uuid.UUID
	Address string
}

type GuessLimit struct {
	now       func() time.Time
	mu        sync.Mutex
	resetAt   time.Time
	byPerson  map[uuid.UUID]int
	byAddress map[string]int
}

func NewGuessLimit(now func() time.Time) *GuessLimit {
	return &GuessLimit{now: now, byPerson: map[uuid.UUID]int{}, byAddress: map[string]int{}}
}

func (l *GuessLimit) take(by Guesser) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); !now.Before(l.resetAt) {
		clear(l.byPerson)
		clear(l.byAddress)
		l.resetAt = now.Add(time.Hour)
	}
	if l.byPerson[by.UserID] >= missesPerPerson || l.byAddress[by.Address] >= missesPerAddress {
		return false
	}
	l.byPerson[by.UserID]++
	l.byAddress[by.Address]++
	return true
}

func (l *GuessLimit) refund(by Guesser) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byPerson[by.UserID] = max(l.byPerson[by.UserID]-1, 0)
	l.byAddress[by.Address] = max(l.byAddress[by.Address]-1, 0)
}
