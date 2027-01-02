package contract

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Member struct {
	UserID     uuid.UUID
	IsCreator  bool
	JoinedAt   time.Time
	LastSeenAt time.Time
}

type Members interface {
	IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error)
	Members(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]Member, error)
	VoterSet(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]uuid.UUID, error)
	CabalsOf(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error)
	MarkSeen(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID, at time.Time) (isMoved bool, err error)
}
