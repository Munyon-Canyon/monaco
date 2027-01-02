package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	ops "github.com/monaco/monaco/apps/backend/internal/modules/ops/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Cabals struct {
	Pictures    PictureStore
	GlobalPause ops.GlobalPause
}

func (a App) Reader() Cabals { return Cabals{Pictures: a.Pictures, GlobalPause: a.GlobalPause} }

func (c Cabals) Cabal(ctx context.Context, q db.Querier, id uuid.UUID) (contract.Cabal, error) {
	cabals, err := c.Cabals(ctx, q, []uuid.UUID{id})
	if err != nil {
		return contract.Cabal{}, err
	}
	cabal, isFound := cabals[id]
	if !isFound {
		return contract.Cabal{}, cabalNotFound()
	}
	return cabal, nil
}

func (c Cabals) Cabals(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]contract.Cabal, error) {
	rows, err := store.New(q).ListCabals(ctx, ids)
	if err != nil {
		return nil, errs.Wrap(err, "list cabals")
	}
	cabals := make(map[uuid.UUID]contract.Cabal, len(rows))
	for _, row := range rows {
		cabal := contract.Cabal{
			ID: row.ID, Name: row.Name, CreatorID: row.CreatorID, JoinCode: row.JoinCode,
			Rules: contract.Rules{
				JoinMode: contract.JoinMode(row.JoinMode), VoterMode: contract.VoterMode(row.VoterMode),
				Threshold: contract.VoteThreshold(row.Threshold), ProposalExpirySeconds: row.ProposalExpirySeconds,
				SlippageBps: row.SlippageBps, MaxTradeBps: row.MaxTradeBps,
			},
			Status: contract.Status(row.Status),
		}
		if row.PictureKey.Valid {
			cabal.PictureURL = c.Pictures.URL(row.PictureKey.String)
		}
		for _, reason := range row.PauseReasons {
			cabal.PauseReasons = append(cabal.PauseReasons, contract.PauseReason(reason))
		}
		cabals[row.ID] = cabal
	}
	return cabals, nil
}

func (c Cabals) IsPaused(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error) {
	cabal, err := c.Cabal(ctx, q, id)
	if err != nil {
		return false, err
	}
	if len(cabal.PauseReasons) > 0 {
		return true, nil
	}
	isOn, err := c.GlobalPause.IsOn(ctx, q)
	return isOn, errs.Wrap(err, "read the global pause")
}

func (Cabals) WindingDown(ctx context.Context, q db.Querier) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListWindingDownCabalIDs(ctx)
	return ids, errs.Wrap(err, "list cabals winding down")
}

func (Cabals) Banned(ctx context.Context, q db.Querier) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListBannedCabalIDs(ctx)
	return ids, errs.Wrap(err, "list banned cabals")
}

func (Cabals) OpenOrClosedAfter(ctx context.Context, q db.Querier, closedAfter time.Time) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListCabalIDsOpenOrClosedAfter(ctx, closedAfter)
	return ids, errs.Wrap(err, "list cabals with a pot")
}

type Members struct{}

func (Members) IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error) {
	member, err := findMember(ctx, q, cabalID, userID)
	return member.Status == store.MemberStatusActive, err
}

func (Members) Members(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]contract.Member, error) {
	rows, err := store.New(q).ListMembers(ctx, store.ListMembersParams{
		CabalID: cabalID, Status: store.MemberStatusActive,
	})
	if err != nil {
		return nil, errs.Wrap(err, "list members")
	}
	members := make([]contract.Member, 0, len(rows))
	for _, row := range rows {
		members = append(members, contract.Member{
			UserID: row.UserID, IsCreator: row.Role == store.MemberRoleCreator,
			JoinedAt: row.JoinedAt.Time, LastSeenAt: row.LastSeenAt.Time,
		})
	}
	return members, nil
}

func (Members) VoterSet(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListVoterSet(ctx, cabalID)
	return ids, errs.Wrap(err, "list voters")
}

func (Members) CabalsOf(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListCabalIDsOfUser(ctx, userID)
	return ids, errs.Wrap(err, "list cabals of user")
}

func (Members) MarkSeen(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID, at time.Time) (bool, error) {
	moved, err := store.New(tx).MarkMemberSeen(ctx, store.MarkMemberSeenParams{
		CabalID: cabalID, UserID: userID, SeenAt: at,
	})
	return moved == 1, errs.Wrap(err, "mark seen")
}
