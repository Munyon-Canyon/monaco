package contract

import "github.com/monaco/monaco/apps/backend/internal/platform/errs"

const (
	CannotFollowSelf      errs.Code = "CannotFollowSelf"
	UserBanned            errs.Code = "UserBanned"
	FollowBlocked         errs.Code = "FollowBlocked"
	CannotBlockSelf       errs.Code = "CannotBlockSelf"
	ReportTargetNotFound  errs.Code = "ReportTargetNotFound"
	FeedItemNotFound      errs.Code = "FeedItemNotFound"
	CommentNotFound       errs.Code = "CommentNotFound"
	CommentNotAuthor      errs.Code = "CommentNotAuthor"
	CommentParentMismatch errs.Code = "CommentParentMismatch"
	CommentMembersOnly    errs.Code = "CommentMembersOnly"
	NotCabalMember        errs.Code = "NotCabalMember"
	ChatParentNotFound    errs.Code = "ChatParentNotFound"
	ChatParentIsReply     errs.Code = "ChatParentIsReply"
	ChatBodyInvalid       errs.Code = "ChatBodyInvalid"
	ChatMessageNotFound   errs.Code = "ChatMessageNotFound"
	ChatMessageNotOwned   errs.Code = "ChatMessageNotOwned"
	ReportNotFound        errs.Code = "ReportNotFound"
)
