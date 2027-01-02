package app

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxUploadsPerHour = 10

type UploadLimit struct {
	now     func() time.Time
	mu      sync.Mutex
	resetAt time.Time
	uploads map[uuid.UUID]int
}

func NewUploadLimit(now func() time.Time) *UploadLimit {
	return &UploadLimit{now: now, uploads: map[uuid.UUID]int{}}
}

func (l *UploadLimit) take(userID uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); !now.Before(l.resetAt) {
		clear(l.uploads)
		l.resetAt = now.Add(time.Hour)
	}
	l.uploads[userID]++
	return l.uploads[userID] <= maxUploadsPerHour
}
