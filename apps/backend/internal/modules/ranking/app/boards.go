package app

import (
	"context"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/store"
	social "github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Boards struct {
	UoW     *db.UnitOfWork
	Census  cabal.Census
	Cabals  cabal.Cabals
	Members cabal.Members
	People  identity.Users
	Blocks  identity.Blocks
	Follows social.Follows
}

type Score struct {
	SubjectID uuid.UUID
	Rank      int64
	Value     ledger.Amount
	Gain      ledger.Amount
	ReturnBps *int64
}

type CabalRow struct {
	Score
	Cabal cabal.Cabal
}

type PersonRow struct {
	Score
	Person identity.Profile
}

type Board[Row any] struct {
	Rows []Row
	Next string
}

func (b Boards) ReadCabalBoard(ctx context.Context, page domain.Page) (Board[CabalRow], error) {
	banned, err := b.Census.Banned(ctx, b.UoW)
	if err != nil {
		return Board[CabalRow]{}, errs.Wrap(err, "list banned cabals")
	}
	scores, err := b.list(ctx, page, store.ListLeaderboardParams{
		SubjectKind: store.LeaderboardSubjectCabal, HiddenIds: orEmpty(banned),
	})
	if err != nil {
		return Board[CabalRow]{}, err
	}
	cards, err := b.Cabals.Cabals(ctx, b.UoW, idsOf(scores.Rows))
	if err != nil {
		return Board[CabalRow]{}, errs.Wrap(err, "read the ranked cabals")
	}
	board := Board[CabalRow]{Next: scores.Next}
	for _, score := range scores.Rows {
		board.Rows = append(board.Rows, CabalRow{Score: score, Cabal: cards[score.SubjectID]})
	}
	return board, nil
}

func (b Boards) ReadPeopleBoard(
	ctx context.Context, viewer uuid.UUID, page domain.Page, isFriendsOnly bool,
) (Board[PersonRow], error) {
	hidden, err := b.hiddenFrom(ctx, viewer)
	if err != nil {
		return Board[PersonRow]{}, err
	}
	listed := []uuid.UUID{}
	if isFriendsOnly {
		following, err := b.Follows.Following(ctx, b.UoW, viewer)
		if err != nil {
			return Board[PersonRow]{}, errs.Wrap(err, "list follows")
		}
		listed = append(listed, viewer)
		listed = append(listed, following...)
	}
	scores, err := b.list(ctx, page, store.ListLeaderboardParams{
		SubjectKind: store.LeaderboardSubjectPerson, OnlyListed: isFriendsOnly, ListedIds: listed,
		HiddenIds: hidden,
	})
	if err != nil {
		return Board[PersonRow]{}, err
	}
	return b.withPeople(ctx, scores)
}

func (b Boards) ReadMembersBoard(
	ctx context.Context, viewer, cabalID uuid.UUID, page domain.Page,
) (Board[PersonRow], error) {
	isMember, err := b.Members.IsMember(ctx, b.UoW, cabalID, viewer)
	if err != nil {
		return Board[PersonRow]{}, errs.Wrap(err, "check membership")
	}
	if !isMember {
		return Board[PersonRow]{}, errs.NewCode(errs.NotFound, cabal.CabalNotFound, "no such cabal")
	}
	members, err := b.Members.Members(ctx, b.UoW, cabalID)
	if err != nil {
		return Board[PersonRow]{}, errs.Wrap(err, "list members")
	}
	memberIDs := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.UserID)
	}
	hidden, err := b.hiddenFrom(ctx, viewer)
	if err != nil {
		return Board[PersonRow]{}, err
	}
	rows, err := store.New(b.UoW).ListMembersBoard(ctx, store.ListMembersBoardParams{
		Range: store.LeaderboardRange(page.Range), CabalID: cabalID, MemberIds: memberIDs,
		HiddenIds: hidden, MaxRows: page.Limit + 1, SkipRows: page.Skip,
	})
	if err != nil {
		return Board[PersonRow]{}, errs.Wrap(err, "read the members board")
	}
	listed := make([]store.ListLeaderboardRow, 0, len(rows))
	for _, row := range rows {
		listed = append(listed, store.ListLeaderboardRow{
			Rank: row.Rank, SubjectID: row.UserID, Value: row.Value, Gain: row.Gain,
			ReturnBps: row.ReturnBps, HasReturn: row.HasReturn,
		})
	}
	scores, err := toScores(page, listed)
	if err != nil {
		return Board[PersonRow]{}, err
	}
	return b.withPeople(ctx, scores)
}

func (b Boards) hiddenFrom(ctx context.Context, viewer uuid.UUID) ([]uuid.UUID, error) {
	unlisted, err := b.People.Unlisted(ctx, b.UoW)
	if err != nil {
		return nil, errs.Wrap(err, "list banned and deleted people")
	}
	blocked, err := b.Blocks.BlockedEither(ctx, b.UoW, viewer)
	return orEmpty(append(unlisted, blocked...)), errs.Wrap(err, "list blocks")
}

func (b Boards) list(
	ctx context.Context, page domain.Page, params store.ListLeaderboardParams,
) (Board[Score], error) {
	params.Range = store.LeaderboardRange(page.Range)
	params.MaxRows, params.SkipRows = page.Limit+1, page.Skip
	params.ListedIds = orEmpty(params.ListedIds)
	rows, err := store.New(b.UoW).ListLeaderboard(ctx, params)
	if err != nil {
		return Board[Score]{}, errs.Wrap(err, "read the leaderboard")
	}
	return toScores(page, rows)
}

func (b Boards) withPeople(ctx context.Context, scores Board[Score]) (Board[PersonRow], error) {
	profiles, err := b.People.Profiles(ctx, b.UoW, idsOf(scores.Rows))
	if err != nil {
		return Board[PersonRow]{}, errs.Wrap(err, "read the ranked people")
	}
	board := Board[PersonRow]{Next: scores.Next}
	for _, score := range scores.Rows {
		board.Rows = append(board.Rows, PersonRow{Score: score, Person: profiles[score.SubjectID]})
	}
	return board, nil
}

func toScores(page domain.Page, rows []store.ListLeaderboardRow) (Board[Score], error) {
	var board Board[Score]
	if len(rows) > int(page.Limit) {
		rows, board.Next = rows[:page.Limit], page.Next()
	}
	for _, row := range rows {
		value, err := ledger.ParseAmount(row.Value)
		if err != nil {
			return Board[Score]{}, err
		}
		gain, err := ledger.ParseAmount(row.Gain)
		if err != nil {
			return Board[Score]{}, err
		}
		score := Score{SubjectID: row.SubjectID, Rank: row.Rank, Value: value, Gain: gain}
		if row.HasReturn {
			score.ReturnBps = &row.ReturnBps
		}
		board.Rows = append(board.Rows, score)
	}
	return board, nil
}

func idsOf(scores []Score) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(scores))
	for _, score := range scores {
		ids = append(ids, score.SubjectID)
	}
	return ids
}

func orEmpty(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
