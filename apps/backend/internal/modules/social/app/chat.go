package app

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Chat struct {
	Thread
	UnreadCount int64 `json:"unread_count"`
}

func (a App) PostChatMessage(ctx context.Context, draft Draft) (uuid.UUID, error) {
	var id uuid.UUID
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.requireChatter(ctx, tx, draft.ThreadID, draft.AuthorID); err != nil {
			return err
		}
		hidden, err := a.hiddenFrom(ctx, tx, draft.AuthorID)
		if err != nil {
			return err
		}
		row := store.InsertCommentParams{
			ThreadKind: store.CommentThreadCabalChat, CabalID: orNull(draft.ThreadID),
			AuthorID: draft.AuthorID, Body: string(draft.Body), ParentID: orNull(draft.ParentID),
		}
		if row.ParentID.Valid {
			if row.ReplyToUserID, err = chatParentAuthor(ctx, tx, draft, hidden); err != nil {
				return err
			}
		}
		if row.MentionedUserIds, err = a.mentionable(ctx, tx, draft.ThreadID, draft.Mentions, hidden); err != nil {
			return err
		}
		inserted, err := store.New(tx).InsertComment(ctx, row)
		if err != nil {
			return errs.Wrap(err, "insert chat message")
		}
		id = inserted.ID
		return emit(ctx, tx, draft.ThreadID, events.ByUser(draft.AuthorID), contract.ChatMessagePosted{
			MessageID: id, CabalID: draft.ThreadID, AuthorID: draft.AuthorID,
			ReplyToUserID: idOrNil(row.ReplyToUserID), MentionedUserIDs: row.MentionedUserIds,
		})
	})
	return id, err
}

func chatParentAuthor(ctx context.Context, q db.Querier, draft Draft, hidden []uuid.UUID) (pgtype.UUID, error) {
	parent, err := liveComment(ctx, q, draft.ParentID, contract.ChatParentNotFound)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if parent.ThreadID != draft.ThreadID || slices.Contains(hidden, parent.AuthorID.Bytes) {
		return pgtype.UUID{}, errs.NewCode(errs.NotFound, contract.ChatParentNotFound, "no such message in this chat")
	}
	if parent.ParentID.Valid {
		return pgtype.UUID{}, errs.NewCode(errs.InvalidInput, contract.ChatParentIsReply, "a reply has no replies")
	}
	return parent.AuthorID, nil
}

func (a App) DeleteChatMessage(ctx context.Context, authorID, cabalID, messageID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.requireChatter(ctx, tx, cabalID, authorID); err != nil {
			return err
		}
		message, err := chatMessage(ctx, tx, cabalID, messageID)
		if err != nil {
			return err
		}
		if message.AuthorID != orNull(authorID) {
			return errs.NewCode(errs.Forbidden, contract.ChatMessageNotOwned, "only the author may delete a message")
		}
		return softDelete(ctx, tx, messageID, authorID, store.CommentDeleterAuthor, contract.ChatMessageNotFound)
	})
}

func (a App) MarkChatSeen(ctx context.Context, userID, cabalID, messageID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.requireChatter(ctx, tx, cabalID, userID); err != nil {
			return err
		}
		message, err := chatMessage(ctx, tx, cabalID, messageID)
		if err != nil {
			return err
		}
		_, err = a.Members.MarkSeen(ctx, tx, cabalID, userID, message.CreatedAt)
		return errs.Wrap(err, "mark chat seen")
	})
}

func (a App) ReadChat(ctx context.Context, viewerID, cabalID uuid.UUID, page domain.Page) (Chat, error) {
	members, err := a.Members.Members(ctx, a.UoW, cabalID)
	if err != nil {
		return Chat{}, errs.Wrap(err, "read members")
	}
	at := memberIn(members, viewerID)
	if at < 0 {
		return Chat{}, notCabalMember()
	}
	hidden, err := a.hiddenFrom(ctx, a.UoW, viewerID)
	if err != nil {
		return Chat{}, err
	}
	seenAt := members[at].LastSeenAt
	unread, err := store.New(a.UoW).CountUnread(ctx, store.CountUnreadParams{
		CabalID: cabalID, ViewerID: viewerID, HiddenUserIds: hidden,
		LastSeenAt: pgtype.Timestamptz{Time: seenAt, Valid: !seenAt.IsZero()},
	})
	if err != nil {
		return Chat{}, errs.Wrap(err, "count unread messages")
	}
	thread, err := a.thread(ctx, a.UoW, viewerID, cabalID, hidden, page)
	return Chat{Thread: thread, UnreadCount: unread}, err
}

func (a App) RealtimeToken(ctx context.Context, userID uuid.UUID) (json.RawMessage, error) {
	cabals, err := a.Members.CabalsOf(ctx, a.UoW, userID)
	if err != nil {
		return nil, errs.Wrap(err, "list cabals")
	}
	channels := make([]string, 0, len(cabals))
	for _, id := range cabals {
		channels = append(channels, channelOf(id))
	}
	token, err := a.Realtime.Token(ctx, userID, channels)
	return token, errs.Wrap(err, "issue realtime token")
}

func (a App) requireChatter(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) error {
	if err := a.requireUnbanned(ctx, q, userID); err != nil {
		return err
	}
	return a.requireMember(ctx, q, cabalID, userID)
}

func (a App) requireMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) error {
	isMember, err := a.Members.IsMember(ctx, q, cabalID, userID)
	if err != nil {
		return errs.Wrap(err, "read membership")
	}
	if !isMember {
		return notCabalMember()
	}
	return nil
}

func chatMessage(ctx context.Context, q db.Querier, cabalID, id uuid.UUID) (store.Comment, error) {
	message, err := liveComment(ctx, q, id, contract.ChatMessageNotFound)
	if err == nil && message.ThreadID != cabalID {
		err = errs.NewCode(errs.NotFound, contract.ChatMessageNotFound, "no such message in this chat")
	}
	return message, err
}

func channelOf(cabalID uuid.UUID) string { return "cabal:" + cabalID.String() }
