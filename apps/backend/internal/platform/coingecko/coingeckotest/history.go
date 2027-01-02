package coingeckotest

import (
	"context"
	"slices"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type History struct {
	mu       sync.Mutex
	prices   map[string][]coingecko.DailyPrice
	isDown   bool
	refusals int
}

func NewHistory() *History { return &History{prices: map[string][]coingecko.DailyPrice{}} }

func (h *History) Set(mint string, prices ...coingecko.DailyPrice) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prices[mint] = prices
}

func (h *History) GoDown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.isDown = true
}

func (h *History) LimitNext(calls int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refusals = calls
}

func (h *History) DailyPrices(_ context.Context, mint string) ([]coingecko.DailyPrice, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.isDown {
		return nil, errs.New(errs.Unavailable, "coingecko is down")
	}
	if h.refusals > 0 {
		h.refusals--
		return nil, errs.New(errs.RateLimited, "coingecko refused the call")
	}
	return slices.Clone(h.prices[mint]), nil
}
