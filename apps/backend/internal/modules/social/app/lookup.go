package app

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) visibleItem(
	ctx context.Context, q db.Querier, id uuid.UUID, hidden []uuid.UUID,
) (store.FeedItem, error) {
	item, err := store.New(q).GetFeedItem(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.FeedItem{}, errs.Wrap(err, "read post")
	}
	if err != nil || slices.Contains(hidden, item.ActorID.Bytes) {
		return store.FeedItem{}, feedItemNotFound()
	}
	if !item.CabalID.Valid {
		return item, nil
	}
	cabals, err := a.Cabals.Cabals(ctx, q, []uuid.UUID{item.CabalID.Bytes})
	if err != nil {
		return store.FeedItem{}, errs.Wrap(err, "read cabal")
	}
	if isBanned(cabals[item.CabalID.Bytes]) {
		return store.FeedItem{}, feedItemNotFound()
	}
	return item, nil
}

func liveComment(ctx context.Context, q db.Querier, id uuid.UUID, missing errs.Code) (store.Comment, error) {
	comment, err := store.New(q).GetComment(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.Comment{}, errs.Wrap(err, "read comment")
	}
	if err != nil || comment.DeletedAt.Valid {
		return store.Comment{}, errs.NewCode(errs.NotFound, missing, "no such comment")
	}
	return comment, nil
}

func feedItemNotFound() error {
	return errs.NewCode(errs.NotFound, contract.FeedItemNotFound, "no such post")
}

func (a App) visibleReply(
	ctx context.Context, q db.Querier, id uuid.UUID, hidden []uuid.UUID,
) (store.Comment, error) {
	comment, err := liveComment(ctx, q, id, contract.CommentNotFound)
	if err != nil {
		return store.Comment{}, err
	}
	if comment.ThreadKind == store.CommentThreadCabalChat || slices.Contains(hidden, comment.AuthorID.Bytes) {
		return store.Comment{}, errs.NewCode(errs.NotFound, contract.CommentNotFound, "no such comment")
	}
	_, err = a.visibleItem(ctx, q, comment.FeedItemID.Bytes, hidden)
	if errs.CodeOf(err) == contract.FeedItemNotFound {
		return store.Comment{}, errs.NewCode(errs.NotFound, contract.CommentNotFound, "no such comment")
	}
	return comment, err
}
