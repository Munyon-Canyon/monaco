package app

import (
	"context"
	"errors"
	"math/big"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Values struct{}

func (Values) CabalValue(ctx context.Context, q db.Querier, cabalID uuid.UUID) (*big.Int, error) {
	return valueOf(ctx, q, store.LeaderboardSubjectCabal, cabalID)
}

func (Values) PersonValue(ctx context.Context, q db.Querier, userID uuid.UUID) (*big.Int, error) {
	return valueOf(ctx, q, store.LeaderboardSubjectPerson, userID)
}

func valueOf(ctx context.Context, q db.Querier, kind store.LeaderboardSubject, id uuid.UUID) (*big.Int, error) {
	text, err := store.New(q).GetSubjectValue(ctx, store.GetSubjectValueParams{SubjectKind: kind, SubjectID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return new(big.Int), nil
	}
	if err != nil {
		return nil, errs.Wrap(err, "read a value from the leaderboard")
	}
	value, err := ledger.ParseAmount(text)
	return value.Big(), err
}
