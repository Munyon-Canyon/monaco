package contract

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Price struct {
	MicrosPerShare *big.Int
	At             time.Time
}

type Prices interface {
	Latest(ctx context.Context, q db.Querier, assets []uuid.UUID) (map[uuid.UUID]Price, error)
}

type SubjectKind string

const (
	AssetSubject SubjectKind = "asset"
	CabalSubject SubjectKind = "cabal"
)

type Subject struct {
	Kind SubjectKind
	ID   uuid.UUID
}

type Range string

const (
	Hour  Range = "1H"
	Day   Range = "1D"
	Week  Range = "1W"
	Month Range = "1M"
	All   Range = "ALL"
)

type Point struct {
	At     time.Time
	Micros *big.Int
}

type CabalPoint struct {
	CabalID     uuid.UUID
	PotMicros   *big.Int
	TotalShares *big.Int
	CabalSeq    int64
}

type History interface {
	Series(ctx context.Context, q db.Querier, subject Subject, window Range) ([]Point, error)
	Append(ctx context.Context, tx *db.Tx, at time.Time, points []CabalPoint) error
}
