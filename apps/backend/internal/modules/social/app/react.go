package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Reaction struct {
	Emoji  string `json:"emoji"`
	Count  int64  `json:"count"`
	IsMine bool   `json:"is_mine"`
}

type reactionTarget struct {
	item, comment pgtype.UUID
}

func (a App) ReactFeedItem(ctx context.Context, userID, itemID uuid.UUID, emoji domain.Emoji) error {
	return a.onTarget(ctx, userID, reactionTarget{item: orNull(itemID)}, addReaction(userID, emoji))
}

func (a App) UnreactFeedItem(ctx context.Context, userID, itemID uuid.UUID, emoji domain.Emoji) error {
	return a.onTarget(ctx, userID, reactionTarget{item: orNull(itemID)}, removeReaction(userID, emoji))
}

func (a App) ReactComment(ctx context.Context, userID, commentID uuid.UUID, emoji domain.Emoji) error {
	return a.onTarget(ctx, userID, reactionTarget{comment: orNull(commentID)}, addReaction(userID, emoji))
}

func (a App) UnreactComment(ctx context.Context, userID, commentID uuid.UUID, emoji domain.Emoji) error {
	return a.onTarget(ctx, userID, reactionTarget{comment: orNull(commentID)}, removeReaction(userID, emoji))
}

type reactionChange func(ctx context.Context, tx *db.Tx, target reactionTarget) error

func (a App) onTarget(ctx context.Context, userID uuid.UUID, target reactionTarget, change reactionChange) error {
	if err := a.Limits.reactions.take(userID); err != nil {
		return err
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		hidden, err := a.hiddenFrom(ctx, tx, userID)
		if err != nil {
			return err
		}
		if target.comment.Valid {
			_, err = a.visibleReply(ctx, tx, target.comment.Bytes, hidden)
		} else {
			_, err = a.visibleItem(ctx, tx, target.item.Bytes, hidden)
		}
		if err != nil {
			return err
		}
		return change(ctx, tx, target)
	})
}

func addReaction(userID uuid.UUID, emoji domain.Emoji) reactionChange {
	return func(ctx context.Context, tx *db.Tx, target reactionTarget) error {
		added, err := store.New(tx).InsertReaction(ctx, store.InsertReactionParams{
			UserID: userID, FeedItemID: target.item, CommentID: target.comment, Emoji: string(emoji),
		})
		if err != nil || added == 0 {
			return errs.Wrap(err, "add reaction")
		}
		return emit(ctx, tx, userID, events.ByUser(userID), contract.ReactionAdded{
			UserID: userID, FeedItemID: idOrNil(target.item), CommentID: idOrNil(target.comment), Emoji: string(emoji),
		})
	}
}

func removeReaction(userID uuid.UUID, emoji domain.Emoji) reactionChange {
	return func(ctx context.Context, tx *db.Tx, target reactionTarget) error {
		removed, err := store.New(tx).DeleteReaction(ctx, store.DeleteReactionParams{
			UserID: userID, FeedItemID: target.item, CommentID: target.comment, Emoji: string(emoji),
		})
		if err != nil || removed == 0 {
			return errs.Wrap(err, "remove reaction")
		}
		return emit(ctx, tx, userID, events.ByUser(userID), contract.ReactionRemoved{
			UserID: userID, FeedItemID: idOrNil(target.item), CommentID: idOrNil(target.comment), Emoji: string(emoji),
		})
	}
}

func commentReactions(
	ctx context.Context, q db.Querier, viewerID uuid.UUID, ids []uuid.UUID,
) (map[uuid.UUID][]Reaction, error) {
	rows, err := store.New(q).CountCommentReactions(ctx, store.CountCommentReactionsParams{
		ViewerID: viewerID, CommentIds: ids,
	})
	reactions := map[uuid.UUID][]Reaction{}
	for _, row := range rows {
		reactions[row.CommentID] = append(reactions[row.CommentID], Reaction{row.Emoji, row.Total, row.IsMine})
	}
	return reactions, errs.Wrap(err, "count reactions")
}

func itemReactions(
	ctx context.Context, q db.Querier, viewerID uuid.UUID, ids []uuid.UUID,
) (map[uuid.UUID][]Reaction, error) {
	rows, err := store.New(q).CountFeedItemReactions(ctx, store.CountFeedItemReactionsParams{
		ViewerID: viewerID, FeedItemIds: ids,
	})
	reactions := map[uuid.UUID][]Reaction{}
	for _, row := range rows {
		reactions[row.FeedItemID] = append(reactions[row.FeedItemID], Reaction{row.Emoji, row.Total, row.IsMine})
	}
	return reactions, errs.Wrap(err, "count reactions")
}
