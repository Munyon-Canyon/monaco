package app

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxChangesPerHour = 60

type ChangeLimit struct {
	now     func() time.Time
	mu      sync.Mutex
	resetAt time.Time
	changes map[uuid.UUID]int
}

func NewChangeLimit(now func() time.Time) *ChangeLimit {
	return &ChangeLimit{now: now, changes: map[uuid.UUID]int{}}
}

func (l *ChangeLimit) take(userID uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); !now.Before(l.resetAt) {
		clear(l.changes)
		l.resetAt = now.Add(time.Hour)
	}
	l.changes[userID]++
	return l.changes[userID] <= maxChangesPerHour
}
