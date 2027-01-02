package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Draft struct {
	AuthorID uuid.UUID
	ThreadID uuid.UUID
	ParentID uuid.UUID
	Body     domain.Body
	Mentions []uuid.UUID
}

type Comment struct {
	ID            uuid.UUID  `json:"id"`
	ParentID      *uuid.UUID `json:"parent_id"`
	Author        *person    `json:"author"`
	ReplyToUserID *uuid.UUID `json:"reply_to_user_id"`
	SystemOutcome *string    `json:"system_outcome"`
	Body          *string    `json:"body"`
	IsDeleted     bool       `json:"is_deleted"`
	Reactions     []Reaction `json:"reactions"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Thread struct {
	Comments   []Comment `json:"comments"`
	NextCursor *string   `json:"next_cursor"`
}

func (a App) CreateComment(ctx context.Context, draft Draft) (uuid.UUID, error) {
	if err := a.Limits.comments.take(draft.AuthorID); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		row, err := a.commentRow(ctx, tx, draft)
		if err != nil {
			return err
		}
		inserted, err := store.New(tx).InsertComment(ctx, row)
		if err != nil {
			return errs.Wrap(err, "insert comment")
		}
		id = inserted.ID
		return emit(ctx, tx, draft.ThreadID, events.ByUser(draft.AuthorID), contract.CommentCreated{
			CommentID: id, FeedItemID: draft.ThreadID, CabalID: idOrNil(row.CabalID), AuthorID: draft.AuthorID,
			ReplyToUserID: idOrNil(row.ReplyToUserID), MentionedUserIDs: row.MentionedUserIds,
		})
	})
	return id, err
}

func (a App) commentRow(
	ctx context.Context, q db.Querier, draft Draft,
) (row store.InsertCommentParams, err error) {
	if err := a.requireUnbanned(ctx, q, draft.AuthorID); err != nil {
		return row, err
	}
	hidden, err := a.hiddenFrom(ctx, q, draft.AuthorID)
	if err != nil {
		return row, err
	}
	item, err := a.visibleItem(ctx, q, draft.ThreadID, hidden)
	if err != nil {
		return row, err
	}
	row = store.InsertCommentParams{
		ThreadKind: store.CommentThreadFeed, FeedItemID: orNull(item.ID),
		AuthorID: draft.AuthorID, Body: string(draft.Body),
	}
	if item.Kind == store.FeedItemKindProposal {
		row.ThreadKind, row.CabalID = store.CommentThreadProposal, item.CabalID
		if err := a.requireCommenter(ctx, q, item.CabalID.Bytes, draft.AuthorID); err != nil {
			return row, err
		}
	}
	if row.ParentID, row.ReplyToUserID, err = a.commentParent(ctx, q, draft, hidden); err != nil {
		return row, err
	}
	row.MentionedUserIds, err = a.mentionable(ctx, q, row.CabalID.Bytes, draft.Mentions, hidden)
	return row, err
}

func (a App) requireCommenter(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) error {
	isMember, err := a.Members.IsMember(ctx, q, cabalID, userID)
	if err != nil {
		return errs.Wrap(err, "read membership")
	}
	if !isMember {
		return errs.NewCode(errs.Forbidden, contract.CommentMembersOnly, "only members comment on a proposal")
	}
	return nil
}

func (a App) commentParent(
	ctx context.Context, q db.Querier, draft Draft, hidden []uuid.UUID,
) (parentID, replyTo pgtype.UUID, err error) {
	if draft.ParentID == uuid.Nil {
		return parentID, replyTo, nil
	}
	parent, err := a.visibleReply(ctx, q, draft.ParentID, hidden)
	if err != nil {
		return parentID, replyTo, err
	}
	if parent.ThreadID != draft.ThreadID {
		return parentID, replyTo, errs.NewCode(
			errs.InvalidInput, contract.CommentParentMismatch, "the parent is on another post",
		)
	}
	if parent.ParentID.Valid {
		return parent.ParentID, parent.AuthorID, nil
	}
	return orNull(parent.ID), parent.AuthorID, nil
}

func (a App) DeleteComment(ctx context.Context, authorID, commentID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		comment, err := liveComment(ctx, tx, commentID, contract.CommentNotFound)
		if err != nil {
			return err
		}
		if comment.ThreadKind == store.CommentThreadCabalChat {
			return errs.NewCode(errs.NotFound, contract.CommentNotFound, "no such comment")
		}
		if comment.AuthorID != orNull(authorID) {
			return errs.NewCode(errs.Forbidden, contract.CommentNotAuthor, "only the author may delete a comment")
		}
		return deleteComment(ctx, tx, comment, events.ByUser(authorID), store.CommentDeleterAuthor)
	})
}

func deleteComment(
	ctx context.Context, tx *db.Tx, comment store.Comment, by events.Actor, kind store.CommentDeleter,
) error {
	if err := softDelete(ctx, tx, comment.ID, by.ID, kind, contract.CommentNotFound); err != nil {
		return err
	}
	return emit(ctx, tx, comment.ThreadID, by, contract.CommentDeleted{
		CommentID: comment.ID, FeedItemID: idOrNil(comment.FeedItemID), CabalID: idOrNil(comment.CabalID),
		DeletedByKind: string(kind),
	})
}

func softDelete(
	ctx context.Context, tx *db.Tx, id, by uuid.UUID, kind store.CommentDeleter, missing errs.Code,
) error {
	deleted, err := store.New(tx).SoftDeleteComment(ctx, store.SoftDeleteCommentParams{
		ID: id, DeletedBy: by, DeletedByKind: kind,
	})
	if err != nil {
		return errs.Wrap(err, "delete comment")
	}
	if deleted == 0 {
		return errs.NewCode(errs.NotFound, missing, "no such comment")
	}
	return nil
}

func (a App) ReadComments(ctx context.Context, viewerID, itemID uuid.UUID, page domain.Page) (Thread, error) {
	hidden, err := a.hiddenFrom(ctx, a.UoW, viewerID)
	if err != nil {
		return Thread{}, err
	}
	if _, err := a.visibleItem(ctx, a.UoW, itemID, hidden); err != nil {
		return Thread{}, err
	}
	return a.thread(ctx, a.UoW, viewerID, itemID, hidden, page)
}

func (a App) thread(
	ctx context.Context, q db.Querier, viewerID, threadID uuid.UUID, hidden []uuid.UUID, page domain.Page,
) (Thread, error) {
	rows, err := store.New(q).ListThread(ctx, store.ListThreadParams{
		ThreadID: threadID, BeforeCreatedAt: page.From.At, BeforeID: page.From.ID,
		HiddenUserIds: hidden, MaxRows: page.Limit + 1,
	})
	if err != nil {
		return Thread{}, errs.Wrap(err, "list comments")
	}
	rows, next := cut(rows, page.Limit, func(c store.Comment) domain.Cursor {
		return domain.Cursor{At: c.CreatedAt, ID: c.ID}
	})
	comments, err := a.viewComments(ctx, q, viewerID, rows)
	return Thread{Comments: comments, NextCursor: next}, err
}

func (a App) viewComments(
	ctx context.Context, q db.Querier, viewerID uuid.UUID, rows []store.Comment,
) ([]Comment, error) {
	ids, authors := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids, authors = append(ids, row.ID), append(authors, row.AuthorID.Bytes)
	}
	people, err := a.people(ctx, q, authors)
	if err != nil {
		return nil, err
	}
	reactions, err := commentReactions(ctx, q, viewerID, ids)
	if err != nil {
		return nil, err
	}
	comments := make([]Comment, 0, len(rows))
	for _, row := range rows {
		comment := Comment{
			ID: row.ID, ParentID: idOrNil(row.ParentID), Author: people[row.AuthorID.Bytes],
			ReplyToUserID: idOrNil(row.ReplyToUserID), IsDeleted: row.DeletedAt.Valid,
			Reactions: append([]Reaction{}, reactions[row.ID]...), CreatedAt: row.CreatedAt,
		}
		if row.SystemOutcome.Valid {
			comment.SystemOutcome = textOrNil(string(row.SystemOutcome.SystemOutcome))
		}
		if row.Body.Valid && !comment.IsDeleted {
			comment.Body = &row.Body.String
		}
		comments = append(comments, comment)
	}
	return comments, nil
}

func (a App) encodeComment(ctx context.Context, q db.Querier, row store.Comment) (json.RawMessage, error) {
	comments, err := a.viewComments(ctx, q, uuid.Nil, []store.Comment{row})
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(comments[0])
	return body, errs.Wrap(err, "encode message")
}

func cut[T any](rows []T, limit int32, cursor func(T) domain.Cursor) (page []T, next *string) {
	if len(rows) <= int(limit) {
		return rows, nil
	}
	rows = rows[:limit]
	return rows, textOrNil(cursor(rows[limit-1]).String())
}
