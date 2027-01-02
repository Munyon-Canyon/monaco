package contract

import "github.com/google/uuid"

type FollowCreated struct {
	FollowerID uuid.UUID `json:"follower_id"`
	FolloweeID uuid.UUID `json:"followee_id"`
	Source     string    `json:"source"`
}

func (FollowCreated) EventType() string   { return "follow.created" }
func (FollowCreated) EventVersion() int32 { return 1 }

type FollowRemoved struct {
	FollowerID uuid.UUID `json:"follower_id"`
	FolloweeID uuid.UUID `json:"followee_id"`
}

func (FollowRemoved) EventType() string   { return "follow.removed" }
func (FollowRemoved) EventVersion() int32 { return 1 }

type BlockCreated struct {
	BlockerID uuid.UUID `json:"blocker_id"`
	BlockedID uuid.UUID `json:"blocked_id"`
}

func (BlockCreated) EventType() string   { return "block.created" }
func (BlockCreated) EventVersion() int32 { return 1 }

type BlockRemoved struct {
	BlockerID uuid.UUID `json:"blocker_id"`
	BlockedID uuid.UUID `json:"blocked_id"`
}

func (BlockRemoved) EventType() string   { return "block.removed" }
func (BlockRemoved) EventVersion() int32 { return 1 }

type ReportCreated struct {
	ReportID   uuid.UUID `json:"report_id"`
	ReporterID uuid.UUID `json:"reporter_id"`
	TargetType string    `json:"target_type"`
	TargetID   uuid.UUID `json:"target_id"`
	Reason     string    `json:"reason"`
}

func (ReportCreated) EventType() string   { return "report.created" }
func (ReportCreated) EventVersion() int32 { return 1 }

type CommentCreated struct {
	CommentID        uuid.UUID   `json:"comment_id"`
	FeedItemID       uuid.UUID   `json:"feed_item_id"`
	CabalID          *uuid.UUID  `json:"cabal_id"`
	AuthorID         uuid.UUID   `json:"author_id"`
	ReplyToUserID    *uuid.UUID  `json:"reply_to_user_id"`
	MentionedUserIDs []uuid.UUID `json:"mentioned_user_ids"`
}

func (CommentCreated) EventType() string   { return "comment.created" }
func (CommentCreated) EventVersion() int32 { return 1 }

type CommentDeleted struct {
	CommentID     uuid.UUID  `json:"comment_id"`
	FeedItemID    *uuid.UUID `json:"feed_item_id"`
	CabalID       *uuid.UUID `json:"cabal_id"`
	DeletedByKind string     `json:"deleted_by_kind"`
}

func (CommentDeleted) EventType() string   { return "comment.deleted" }
func (CommentDeleted) EventVersion() int32 { return 1 }

type ReactionAdded struct {
	UserID     uuid.UUID  `json:"user_id"`
	FeedItemID *uuid.UUID `json:"feed_item_id"`
	CommentID  *uuid.UUID `json:"comment_id"`
	Emoji      string     `json:"emoji"`
}

func (ReactionAdded) EventType() string   { return "reaction.added" }
func (ReactionAdded) EventVersion() int32 { return 1 }

type ReactionRemoved struct {
	UserID     uuid.UUID  `json:"user_id"`
	FeedItemID *uuid.UUID `json:"feed_item_id"`
	CommentID  *uuid.UUID `json:"comment_id"`
	Emoji      string     `json:"emoji"`
}

func (ReactionRemoved) EventType() string   { return "reaction.removed" }
func (ReactionRemoved) EventVersion() int32 { return 1 }

type ChatMessagePosted struct {
	MessageID        uuid.UUID   `json:"message_id"`
	CabalID          uuid.UUID   `json:"cabal_id"`
	AuthorID         uuid.UUID   `json:"author_id"`
	ReplyToUserID    *uuid.UUID  `json:"reply_to_user_id"`
	MentionedUserIDs []uuid.UUID `json:"mentioned_user_ids"`
}

func (ChatMessagePosted) EventType() string   { return "chat.message_posted" }
func (ChatMessagePosted) EventVersion() int32 { return 1 }
