package http

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const maxMentions = 10

func (a API) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/users/{id}/follow":   a.once(a.follow),
		"DELETE /v1/users/{id}/follow": a.signedIn(on("id", a.App.Unfollow)),
		"POST /v1/users/{id}/block":    a.once(on("id", a.App.BlockUser)),
		"DELETE /v1/users/{id}/block":  a.signedIn(on("id", a.App.UnblockUser)),
		"POST /v1/reports":             a.once(a.report),

		"GET /v1/feed":                           a.signedIn(a.readFeed),
		"GET /v1/feed/{id}/comments":             a.signedIn(a.readComments),
		"POST /v1/feed/{id}/comments":            a.once(a.createComment),
		"DELETE /v1/feed/comments/{comment_id}":  a.signedIn(on("comment_id", a.App.DeleteComment)),
		"PUT /v1/feed/{id}/reactions/{emoji}":    a.signedIn(react("id", a.App.ReactFeedItem)),
		"DELETE /v1/feed/{id}/reactions/{emoji}": a.signedIn(react("id", a.App.UnreactFeedItem)),
		"PUT /v1/feed/comments/{comment_id}/reactions/{emoji}": a.signedIn(
			react("comment_id", a.App.ReactComment),
		),
		"DELETE /v1/feed/comments/{comment_id}/reactions/{emoji}": a.signedIn(
			react("comment_id", a.App.UnreactComment),
		),
		"PUT /v1/me/feed-mutes":                              a.signedIn(a.mute),
		"DELETE /v1/me/feed-mutes/{target_type}/{target_id}": a.signedIn(a.unmute),

		"GET /v1/cabals/{id}/messages":                 a.signedIn(a.readChat),
		"POST /v1/cabals/{id}/messages":                a.once(a.postChatMessage),
		"DELETE /v1/cabals/{id}/messages/{message_id}": a.signedIn(a.deleteChatMessage),
		"POST /v1/cabals/{id}/chat/seen":               a.once(a.markChatSeen),
		"POST /v1/realtime/token":                      a.signedIn(a.realtimeToken),

		"GET /v1/admin/reports":                  a.signedIn(a.listOpenReports),
		"POST /v1/admin/reports/{id}/resolve":    a.once(a.resolveReport),
		"DELETE /v1/admin/comments/{comment_id}": a.signedIn(a.removeComment),
	}
}

func on(name string, run func(ctx context.Context, userID, targetID uuid.UUID) error) endpoint {
	return func(r *http.Request, userID uuid.UUID) (any, error) {
		id, err := pathID(r, name)
		if err != nil {
			return nil, err
		}
		return nil, run(r.Context(), userID, id)
	}
}

func react(
	name string, run func(ctx context.Context, userID, targetID uuid.UUID, emoji domain.Emoji) error,
) endpoint {
	return func(r *http.Request, userID uuid.UUID) (any, error) {
		id, err := pathID(r, name)
		if err != nil {
			return nil, err
		}
		emoji, err := domain.ParseEmoji(r.PathValue("emoji"))
		if err != nil {
			return nil, err
		}
		return nil, run(r.Context(), userID, id, emoji)
	}
}

func (a API) follow(r *http.Request, userID uuid.UUID) (any, error) {
	var body struct {
		Source string `json:"source"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	source, err := domain.ParseFollowSource(body.Source)
	if err != nil {
		return nil, err
	}
	return on("id", func(ctx context.Context, userID, followeeID uuid.UUID) error {
		return a.App.Follow(ctx, userID, followeeID, source)
	})(r, userID)
}

func (a API) report(r *http.Request, userID uuid.UUID) (any, error) {
	var body struct {
		TargetType string    `json:"target_type"`
		TargetID   uuid.UUID `json:"target_id"`
		Reason     string    `json:"reason"`
		Note       string    `json:"note"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	target, err := domain.ParseReportTarget(body.TargetType, body.TargetID)
	if err != nil {
		return nil, err
	}
	reason, err := domain.ParseReportReason(body.Reason)
	if err != nil {
		return nil, err
	}
	note, err := domain.ParseNote(body.Note)
	if err != nil {
		return nil, err
	}
	return nil, a.App.CreateReport(r.Context(), app.NewReport{
		ReporterID: userID, Target: target, Reason: reason, Note: note,
	})
}

func (a API) readFeed(r *http.Request, userID uuid.UUID) (any, error) {
	tab := r.URL.Query().Get("tab")
	if tab != "" && tab != "all" && tab != "following" {
		return nil, errs.New(errs.InvalidInput, "the tab is all or following")
	}
	page, err := pageOf(r, domain.NewestFirst())
	if err != nil {
		return nil, err
	}
	return a.App.ReadFeed(r.Context(), userID, tab == "following", page)
}

func (a API) readComments(r *http.Request, userID uuid.UUID) (any, error) {
	id, page, err := idAndPage(r)
	if err != nil {
		return nil, err
	}
	return a.App.ReadComments(r.Context(), userID, id, page)
}

func (a API) readChat(r *http.Request, userID uuid.UUID) (any, error) {
	id, page, err := idAndPage(r)
	if err != nil {
		return nil, err
	}
	return a.App.ReadChat(r.Context(), userID, id, page)
}

func (a API) createComment(r *http.Request, userID uuid.UUID) (any, error) {
	draft, err := readDraft(r, userID, domain.ParseCommentBody)
	if err != nil {
		return nil, err
	}
	id, err := a.App.CreateComment(r.Context(), draft)
	return createdResponse{ID: id}, err
}

func (a API) postChatMessage(r *http.Request, userID uuid.UUID) (any, error) {
	draft, err := readDraft(r, userID, domain.ParseChatBody)
	if err != nil {
		return nil, err
	}
	id, err := a.App.PostChatMessage(r.Context(), draft)
	return createdResponse{ID: id}, err
}

func readDraft(
	r *http.Request, authorID uuid.UUID, parse func(raw string) (domain.Body, error),
) (app.Draft, error) {
	var body struct {
		Body             string      `json:"body"`
		ParentID         uuid.UUID   `json:"parent_id"`
		MentionedUserIDs []uuid.UUID `json:"mentioned_user_ids"`
	}
	threadID, err := pathID(r, "id")
	if err != nil {
		return app.Draft{}, err
	}
	if err := readJSON(r, &body); err != nil {
		return app.Draft{}, err
	}
	if len(body.MentionedUserIDs) > maxMentions {
		return app.Draft{}, errs.New(errs.InvalidInput, "a message mentions at most 10 people")
	}
	text, err := parse(body.Body)
	return app.Draft{
		AuthorID: authorID, ThreadID: threadID, ParentID: body.ParentID, Body: text, Mentions: body.MentionedUserIDs,
	}, err
}

func (a API) deleteChatMessage(r *http.Request, userID uuid.UUID) (any, error) {
	cabalID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	messageID, err := pathID(r, "message_id")
	if err != nil {
		return nil, err
	}
	return nil, a.App.DeleteChatMessage(r.Context(), userID, cabalID, messageID)
}

func (a API) markChatSeen(r *http.Request, userID uuid.UUID) (any, error) {
	var body struct {
		MessageID uuid.UUID `json:"message_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return on("id", func(ctx context.Context, userID, cabalID uuid.UUID) error {
		return a.App.MarkChatSeen(ctx, userID, cabalID, body.MessageID)
	})(r, userID)
}

func (a API) realtimeToken(r *http.Request, userID uuid.UUID) (any, error) {
	return a.App.RealtimeToken(r.Context(), userID)
}

func (a API) mute(r *http.Request, userID uuid.UUID) (any, error) {
	var body struct {
		TargetType string `json:"target_type"`
		TargetID   string `json:"target_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	target, err := domain.ParseMuteTarget(body.TargetType, body.TargetID)
	if err != nil {
		return nil, err
	}
	return nil, a.App.MuteFeedTarget(r.Context(), userID, target)
}

func (a API) unmute(r *http.Request, userID uuid.UUID) (any, error) {
	target, err := domain.ParseMuteTarget(r.PathValue("target_type"), r.PathValue("target_id"))
	if err != nil {
		return nil, err
	}
	return nil, a.App.UnmuteFeedTarget(r.Context(), userID, target)
}

func (a API) listOpenReports(r *http.Request, userID uuid.UUID) (any, error) {
	page, err := pageOf(r, domain.OldestFirst())
	if err != nil {
		return nil, err
	}
	return a.App.ListOpenReports(r.Context(), userID, page)
}

func (a API) resolveReport(r *http.Request, adminID uuid.UUID) (any, error) {
	var body struct {
		Reason        string `json:"reason"`
		RemoveComment bool   `json:"remove_comment"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return on("id", func(ctx context.Context, adminID, reportID uuid.UUID) error {
		order := app.AdminOrder{AdminID: adminID, TargetID: reportID, Reason: body.Reason}
		return a.App.ResolveReport(ctx, order, body.RemoveComment)
	})(r, adminID)
}

func (a API) removeComment(r *http.Request, adminID uuid.UUID) (any, error) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return on("comment_id", func(ctx context.Context, adminID, commentID uuid.UUID) error {
		return a.App.RemoveComment(ctx, app.AdminOrder{AdminID: adminID, TargetID: commentID, Reason: body.Reason})
	})(r, adminID)
}

func pageOf(r *http.Request, first domain.Cursor) (domain.Page, error) {
	query := r.URL.Query()
	return domain.ParsePage(query.Get("cursor"), query.Get("limit"), first)
}

func idAndPage(r *http.Request) (uuid.UUID, domain.Page, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return uuid.Nil, domain.Page{}, err
	}
	page, err := pageOf(r, domain.NewestFirst())
	return id, page, err
}
