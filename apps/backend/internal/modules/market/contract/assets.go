package contract

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Tradability string

const (
	Tradable   Tradability = "tradable"
	Untradable Tradability = "untradable"
	Paused     Tradability = "paused"
)

type Multiplier struct {
	Num int64
	Den int64
}

type NextMultiplier struct {
	Multiplier
	At time.Time
}

type Asset struct {
	ID             uuid.UUID
	Symbol         string
	Mint           string
	Decimals       int16
	DisplayName    string
	LogoURL        string
	Multiplier     Multiplier
	NextMultiplier NextMultiplier
	Tradability    Tradability
}

func (a Asset) SharesPerToken(at time.Time) Multiplier {
	if a.NextMultiplier.Den != 0 && !at.Before(a.NextMultiplier.At) {
		return a.NextMultiplier.Multiplier
	}
	return a.Multiplier
}

type Assets interface {
	Asset(ctx context.Context, q db.Querier, id uuid.UUID) (Asset, error)
	BySymbol(ctx context.Context, q db.Querier, symbol string) (Asset, error)
	Tradable(ctx context.Context, q db.Querier, id uuid.UUID) (Tradability, error)
}

type Catalog interface {
	ByMint(ctx context.Context, q db.Querier, mints []string) (map[string]Asset, error)
}
