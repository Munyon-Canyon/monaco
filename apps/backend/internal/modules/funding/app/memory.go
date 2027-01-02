package app

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type Memory struct {
	mu            sync.Mutex
	shortCabals   map[uuid.UUID]bool
	firstMissedAt map[uuid.UUID]time.Time
}

func NewMemory() *Memory {
	return &Memory{shortCabals: map[uuid.UUID]bool{}, firstMissedAt: map[uuid.UUID]time.Time{}}
}

func (m *Memory) wasShort(cabalID uuid.UUID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shortCabals[cabalID]
}

func (m *Memory) setShort(cabalID uuid.UUID, isShort bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if isShort {
		m.shortCabals[cabalID] = true
		return
	}
	delete(m.shortCabals, cabalID)
}

func (m *Memory) firstMiss(chainTxID uuid.UUID, now time.Time) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, isKnown := m.firstMissedAt[chainTxID]; !isKnown {
		m.firstMissedAt[chainTxID] = now
	}
	return m.firstMissedAt[chainTxID]
}

func (m *Memory) forgetMiss(chainTxID uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.firstMissedAt, chainTxID)
}
