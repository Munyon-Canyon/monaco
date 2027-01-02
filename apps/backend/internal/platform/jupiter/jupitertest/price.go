package jupitertest

import (
	"context"
	"maps"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Prices struct {
	mu        sync.Mutex
	micros    map[string]int64
	isDown    bool
	isHanging bool
}

func NewPrices() *Prices { return &Prices{micros: map[string]int64{}} }

func (p *Prices) Set(mint string, microsPerShare int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.micros[mint] = microsPerShare
}

func (p *Prices) SetDown(isDown bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isDown = isDown
}

func (p *Prices) Hang() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isHanging = true
}

func (p *Prices) MicrosPerShare(ctx context.Context, mints []string) (map[string]int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isHanging {
		<-ctx.Done()
		return nil, errs.WrapCode(ctx.Err(), errs.Unavailable, errs.Unavailable, "jupiter did not answer")
	}
	if p.isDown {
		return nil, errs.New(errs.Unavailable, "jupiter is down")
	}
	asked := map[string]bool{}
	for _, mint := range mints {
		asked[mint] = true
	}
	answer := maps.Clone(p.micros)
	maps.DeleteFunc(answer, func(mint string, _ int64) bool { return !asked[mint] })
	return answer, nil
}
