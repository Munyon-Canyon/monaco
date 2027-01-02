package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	NotCabalMember   errs.Code = "NotCabalMember"
	AssetUntradable  errs.Code = "AssetUntradable"
	AssetPaused      errs.Code = "AssetPaused"
	PriceUnavailable errs.Code = "PriceUnavailable"
)

type Users interface {
	Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]identity.Profile, error)
	Standing(ctx context.Context, q db.Querier, id uuid.UUID) (identity.Standing, error)
	IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error)
}

type Rules struct {
	IsUnanimous   bool
	ExpirySeconds int32
	SlippageBps   int32
	MaxTradeBps   int32
}

type Cabals interface {
	Rules(ctx context.Context, q db.Querier, cabalID uuid.UUID) (Rules, error)
}

type Members interface {
	IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error)
	VoterSet(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]uuid.UUID, error)
}

type Tradability string

const (
	Tradable   Tradability = "tradable"
	Untradable Tradability = "untradable"
	Paused     Tradability = "paused"
)

type Asset struct{ Decimals int32 }

type Assets interface {
	Asset(ctx context.Context, q db.Querier, id uuid.UUID) (Asset, error)
	Tradable(ctx context.Context, q db.Querier, id uuid.UUID) (Tradability, error)
}

type Price struct {
	MicrosPerToken int64
	At             time.Time
}

type Prices interface {
	Latest(ctx context.Context, q db.Querier, assetIDs []uuid.UUID) (map[uuid.UUID]Price, error)
}

type Quote struct {
	OutAmount int64
	At        time.Time
}

type Quotes interface {
	Quote(ctx context.Context, assetID uuid.UUID, side contract.Side, amount int64) (Quote, error)
}

type Swaps interface {
	HasLiveSwap(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (bool, error)
}

type Pot struct {
	CashMicros  int64
	Units       map[uuid.UUID]int64
	ValueMicros int64
}

type Pots interface {
	LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
	Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (Pot, error)
}
