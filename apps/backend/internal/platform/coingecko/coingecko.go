package coingecko

import (
	"context"
	"time"
)

type DailyPrice struct {
	At             time.Time
	MicrosPerShare int64
}

type HistoryAPI interface {
	DailyPrices(ctx context.Context, mint string) ([]DailyPrice, error)
}
