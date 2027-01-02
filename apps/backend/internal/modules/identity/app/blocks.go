package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Blocks struct{}

func (Blocks) Block(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (bool, error) {
	added, err := store.New(tx).InsertBlock(ctx, store.InsertBlockParams{BlockerID: blocker, BlockedID: blocked})
	return added == 1, errs.Wrap(err, "block")
}

func (Blocks) Unblock(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (bool, error) {
	removed, err := store.New(tx).DeleteBlock(ctx, store.DeleteBlockParams{BlockerID: blocker, BlockedID: blocked})
	return removed == 1, errs.Wrap(err, "unblock")
}

func (Blocks) IsBlockedEither(ctx context.Context, q db.Querier, a, b uuid.UUID) (bool, error) {
	isBlocked, err := store.New(q).IsBlockedEither(ctx, store.IsBlockedEitherParams{UserA: a, UserB: b})
	return isBlocked, errs.Wrap(err, "read block")
}

func (Blocks) BlockedEither(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListBlockedEither(ctx, userID)
	return ids, errs.Wrap(err, "list blocks")
}
