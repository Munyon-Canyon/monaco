package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Holding struct {
	Mint  string
	Units ledger.Amount
}

type Pot struct {
	Cash        ledger.Amount
	Holdings    []Holding
	TotalShares ledger.Amount
}

type Pots interface {
	Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (Pot, error)
}

type Price struct {
	MicrosPerToken ledger.Amount
	Decimals       int
	At             time.Time
}

type Prices interface {
	Latest(ctx context.Context, q db.Querier, mints []string) (map[string]Price, error)
}

type CabalPoint struct {
	CabalID     uuid.UUID
	Value       ledger.Amount
	TotalShares ledger.Amount
	CabalSeq    int64
}

type History interface {
	Append(ctx context.Context, tx *db.Tx, at time.Time, points []CabalPoint) (written int64, err error)
}

type Ledger interface {
	LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error
	Holders(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]ledger.Holder, error)
	CabalSeq(ctx context.Context, q db.Querier, cabalID uuid.UUID) (int64, error)
}

type OpenCabals interface {
	OpenOrClosedAfter(ctx context.Context, q db.Querier, closedAfter time.Time) ([]uuid.UUID, error)
}

type CabalCard struct {
	ID         uuid.UUID
	Name       string
	PictureURL string
}

type Cabals interface {
	Banned(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
	Cabals(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]CabalCard, error)
}

type Members interface {
	IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error)
	Members(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]uuid.UUID, error)
}

type People interface {
	Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]identity.Profile, error)
	Unlisted(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
}

type Blocks interface {
	BlockedEither(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error)
}

type Follows interface {
	Following(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error)
}

type Publisher interface {
	Publish(ctx context.Context, channel string, message any) error
}
