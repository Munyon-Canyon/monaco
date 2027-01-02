package contract

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type (
	Status        string
	JoinMode      string
	VoterMode     string
	VoteThreshold string
	PauseReason   string
)

const (
	Active      Status = "active"
	WindingDown Status = "winding_down"
	Closed      Status = "closed"

	JoinOpen      JoinMode = "open"
	JoinByRequest JoinMode = "request"

	EveryoneVotes VoterMode = "all"
	ListedVoters  VoterMode = "list"

	Majority  VoteThreshold = "majority"
	Unanimous VoteThreshold = "unanimous"

	PausedByOps              PauseReason = "ops"
	PausedByReconcileDeficit PauseReason = "reconcile_deficit"
	PausedByStuckSwap        PauseReason = "swap_stuck"
)

type Rules struct {
	JoinMode              JoinMode
	VoterMode             VoterMode
	Threshold             VoteThreshold
	ProposalExpirySeconds int32
	SlippageBps           int32
	MaxTradeBps           int32
}

type Cabal struct {
	ID           uuid.UUID
	Name         string
	PictureURL   string
	CreatorID    uuid.UUID
	JoinCode     string
	Rules        Rules
	Status       Status
	PauseReasons []PauseReason
}

type Cabals interface {
	Cabal(ctx context.Context, q db.Querier, id uuid.UUID) (Cabal, error)
	Cabals(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]Cabal, error)
	IsPaused(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error)
	WindingDown(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
}

type Census interface {
	Banned(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
	OpenOrClosedAfter(ctx context.Context, q db.Querier, closedAfter time.Time) ([]uuid.UUID, error)
}

type Lifecycle interface {
	Pause(ctx context.Context, tx *db.Tx, id uuid.UUID, reason PauseReason) (isNew bool, err error)
	ClearPause(ctx context.Context, tx *db.Tx, id uuid.UUID, reason PauseReason) (isCleared bool, err error)
	MarkWoundDown(ctx context.Context, tx *db.Tx, id uuid.UUID) (isClosed bool, err error)
}
