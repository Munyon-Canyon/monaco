package app

import (
	"context"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/coingecko"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

type Token struct {
	Symbol         string
	Mint           string
	Decimals       int16
	DisplayName    string
	LogoURL        string
	IsTradable     bool
	Multiplier     contract.Multiplier
	NextMultiplier contract.NextMultiplier
	Volume24h      *big.Int
}

type XStocks interface {
	Tokens(ctx context.Context) ([]Token, error)
}

type App struct {
	UoW       *db.UnitOfWork
	Jupiter   jupiter.PriceAPI
	XStocks   XStocks
	CoinGecko coingecko.HistoryAPI
	Now       func() time.Time
	Pause     func(ctx context.Context, d time.Duration) error
}

func numeric(v *big.Int) pgtype.Numeric { return pgtype.Numeric{Int: v, Valid: v != nil} }

func integer(n pgtype.Numeric) *big.Int {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n.Exp)), nil)
	return scale.Mul(scale, n.Int)
}
