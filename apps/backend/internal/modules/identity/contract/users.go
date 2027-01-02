package contract

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Standing string

const (
	Active  Standing = "active"
	Banned  Standing = "banned"
	Deleted Standing = "deleted"
)

type Profile struct {
	ID          uuid.UUID
	Handle      string
	DisplayName string
	PhotoURL    string
	Standing    Standing
}

type PushKind string

const (
	PushProposalOpened PushKind = "proposal_opened"
	PushVoteClosing    PushKind = "vote_closing"
	PushTradeDone      PushKind = "trade_done"
	PushMoney          PushKind = "money"
	PushReplies        PushKind = "replies"
)

type People interface {
	Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]Profile, error)
	ByHandle(ctx context.Context, q db.Querier, handle string) (Profile, error)
	Standing(ctx context.Context, q db.Querier, id uuid.UUID) (Standing, error)
}

type Listings interface {
	Unlisted(ctx context.Context, q db.Querier) ([]uuid.UUID, error)
}

type Admins interface {
	IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error)
	SetAdmin(ctx context.Context, tx *db.Tx, id uuid.UUID, isAdmin bool) error
}

type AdminCensus interface {
	HasAdmin(ctx context.Context, q db.Querier) (bool, error)
}

type PushSwitches interface {
	PushOff(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID][]PushKind, error)
	SetPushOff(ctx context.Context, tx *db.Tx, id uuid.UUID, off []PushKind) error
}

type Users interface {
	People
	Listings
	Admins
	AdminCensus
	PushSwitches
}
