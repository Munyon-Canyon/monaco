package app

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Limits struct {
	comments, reactions, mutes, reports *limit
}

func NewLimits(now func() time.Time) *Limits {
	every := func(window time.Duration, most int) *limit {
		return &limit{now: now, window: window, most: most, used: map[uuid.UUID]int{}}
	}
	return &Limits{
		comments: every(time.Minute, 20), reactions: every(time.Minute, 60),
		mutes: every(time.Minute, 60), reports: every(time.Hour, 10),
	}
}

type limit struct {
	now     func() time.Time
	window  time.Duration
	most    int
	mu      sync.Mutex
	resetAt time.Time
	used    map[uuid.UUID]int
}

func (l *limit) take(userID uuid.UUID) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); !now.Before(l.resetAt) {
		clear(l.used)
		l.resetAt = now.Add(l.window)
	}
	l.used[userID]++
	if l.used[userID] > l.most {
		return errs.New(errs.RateLimited, "too many requests, try again later")
	}
	return nil
}
