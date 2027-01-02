package social_test

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/social"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (w *world) feed(as uuid.UUID, query string) []uuid.UUID {
	w.t.Helper()
	posts := w.mustCall(as, "GET /v1/feed"+query, "").Posts
	seen := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		seen = append(seen, post.ID)
	}
	return seen
}

func (w *world) requireFeed(as uuid.UUID, query string, want ...uuid.UUID) {
	w.t.Helper()
	if got := w.feed(as, query); !slices.Equal(got, want) {
		w.t.Fatalf("feed%s shows %v, want %v", query, got, want)
	}
}

func (w *world) follow(as, who uuid.UUID) {
	w.t.Helper()
	w.mustCall(as, "POST /v1/users/"+who.String()+"/follow", `{"source":"profile"}`)
}

func (w *world) block(as, who uuid.UUID) {
	w.t.Helper()
	w.mustCall(as, "POST /v1/users/"+who.String()+"/block", "")
}

func TestRepeatedFollowsAndUnfollowsTellOthersOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	w.follow(ana, ben)
	w.follow(ana, ben)
	following, err := w.module.Follows.Following(t.Context(), w.uow, ana)
	if err != nil || !slices.Equal(following, []uuid.UUID{ben}) {
		t.Fatalf("follows %v, %v", following, err)
	}
	for range 2 {
		w.mustCall(ana, "DELETE /v1/users/"+ben.String()+"/follow", "")
	}
	w.requireEvents("follow.created", "follow.removed")
}

func TestABlockEndsFollowsBothWaysAndTheUnblockDoesNotRestoreThem(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	w.follow(ana, ben)
	w.follow(ben, ana)
	w.block(ana, ben)
	w.block(ana, ben)
	for range 2 {
		w.mustCall(ana, "DELETE /v1/users/"+ben.String()+"/block", "")
	}
	w.requireEvents(
		"follow.created",
		"follow.created",
		"follow.removed",
		"follow.removed",
		"block.created",
		"block.removed",
	)
	var follows int
	w.scan(&follows, `SELECT count(*) FROM follows`)
	if follows != 0 {
		t.Fatalf("%d follows survived the block", follows)
	}
}

func TestAFollowThatRacesABlockNeverOutlivesIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for i := range 20 {
		ana, ben := w.newUser(fmt.Sprint("ana", i)), w.newUser(fmt.Sprint("ben", i))
		var wg sync.WaitGroup
		for j, call := range []func(key string) reply{
			func(key string) reply {
				return w.send(t.Context(), ana, "POST /v1/users/"+ben.String()+"/follow", `{"source":"feed"}`, key)
			},
			func(key string) reply {
				return w.send(t.Context(), ben, "POST /v1/users/"+ana.String()+"/block", "", key)
			},
		} {
			key := fmt.Sprintf("00000000-0000-4000-9000-%012d", 2*i+j)
			wg.Go(func() {
				if got := call(key); got.Status >= 500 {
					t.Errorf("replied %d %s", got.Status, got.Code)
				}
			})
		}
		wg.Wait()
	}
	var follows int
	w.scan(&follows, `SELECT count(*) FROM follows`)
	if follows != 0 {
		t.Fatalf("%d follows survived a block", follows)
	}
}

func TestABlockHidesPostsCommentsAndChatFromBothPeople(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat := w.newUser("ana"), w.newUser("ben"), w.newUser("cat")
	cabal := w.newCabal(ana, ben, cat)
	bens, cats := w.newPost(ben), w.newPost(cat)
	reply := w.comment(ben, cats, "first")
	w.comment(ana, cats, "second")
	w.say(ben, cabal, "gm")
	w.say(ana, cabal, "gm ben")
	w.block(ana, ben)

	w.requireFeed(ana, "", cats)
	w.requireFeed(cat, "", cats, bens)
	for _, viewer := range []uuid.UUID{ana, ben} {
		thread := w.mustCall(viewer, "GET /v1/feed/"+cats.String()+"/comments", "").Comments
		chat := w.mustCall(viewer, "GET /v1/cabals/"+cabal.String()+"/messages", "")
		if len(thread) != 1 || thread[0].Author.ID != viewer ||
			len(chat.Comments) != 1 || chat.Comments[0].Author.ID != viewer || chat.UnreadCount != 0 {
			t.Errorf("a blocked person shows in %+v or %+v", thread, chat)
		}
		if posts := w.mustCall(viewer, "GET /v1/feed?limit=1", "").Posts; posts[0].ReplyCount != 1 {
			t.Errorf("the reply count tells of hidden replies: %d", posts[0].ReplyCount)
		}
	}
	for route, want := range map[string]string{
		"POST /v1/feed/" + bens.String() + "/comments":                 "FeedItemNotFound",
		"GET /v1/feed/" + bens.String() + "/comments":                  "FeedItemNotFound",
		"PUT /v1/feed/" + bens.String() + "/reactions/heart":           "FeedItemNotFound",
		"PUT /v1/feed/comments/" + reply.String() + "/reactions/heart": "CommentNotFound",
	} {
		if got := w.call(ana, route, `{"body":"hi"}`); got.Code != want {
			t.Errorf("%s replied %d %q", route, got.Status, got.Code)
		}
	}
}

func TestAnAnswerToAReplyJoinsItsThreadAndNotifiesTheRightPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	postID := w.newPost(ana)
	top := w.comment(ana, postID, "top")
	route := "POST /v1/feed/" + postID.String() + "/comments"
	first := w.mustCall(ben, route, fmt.Sprintf(`{"body":"first","parent_id":%q}`, top)).ID
	w.mustCall(ana, route, fmt.Sprintf(`{"body":"second","parent_id":%q}`, first))
	got := w.mustCall(ana, "GET /v1/feed/"+postID.String()+"/comments", "").Comments
	if len(got) != 3 || *got[0].ParentID != top || *got[0].ReplyToUserID != ben || *got[1].ReplyToUserID != ana {
		t.Fatalf("the thread reads %+v", got)
	}
	var notified uuid.UUID
	w.scan(&notified, `SELECT payload ->> 'reply_to_user_id' FROM events ORDER BY occurred_at DESC LIMIT 1`)
	if notified != ben {
		t.Fatalf("%s is notified, want ben", notified)
	}
}

func TestAMentionNeverReachesSomeoneOutsideTheChatOrBlocked(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat, dan := w.newUser("ana"), w.newUser("ben"), w.newUser("cat"), w.newUser("dan")
	cabal := w.newCabal(ana, ben, dan)
	w.block(dan, ana)
	w.mustCall(ana, "POST /v1/cabals/"+cabal.String()+"/messages", fmt.Sprintf(
		`{"body":"gm","mentioned_user_ids":[%q,%q,%q,%q,%q]}`, ben, ben, cat, dan, w.newID()))
	var mentioned []uuid.UUID
	w.scan(&mentioned, `SELECT mentioned_user_ids FROM comments`)
	if !slices.Equal(mentioned, []uuid.UUID{ben}) {
		t.Fatalf("mentioned %v, want ben once", mentioned)
	}
}

func TestADeletedCommentKeepsItsPlaceWithoutItsText(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	postID := w.newPost(ana)
	id := w.comment(ana, postID, "oops")
	route := "DELETE /v1/feed/comments/" + id.String()
	w.mustCall(ana, route, "")
	if got := w.call(ana, route, ""); got.Code != "CommentNotFound" {
		t.Fatalf("a second delete replied %d %q", got.Status, got.Code)
	}
	thread := w.mustCall(ana, "GET /v1/feed/"+postID.String()+"/comments", "").Comments
	if len(thread) != 1 || !thread[0].IsDeleted || thread[0].Body != nil {
		t.Fatalf("the thread reads %+v", thread)
	}
	if posts := w.mustCall(ana, "GET /v1/feed", "").Posts; posts[0].ReplyCount != 0 {
		t.Fatalf("a deleted comment still counts: %d", posts[0].ReplyCount)
	}
	w.requireEvents("comment.created", "comment.deleted")
}

func TestARetriedMessageIsPostedOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	route, key := "POST /v1/cabals/"+w.newCabal(ana).String()+"/messages", w.newID().String()
	first := w.send(t.Context(), ana, route, `{"body":"gm"}`, key)
	retry := w.send(t.Context(), ana, route, `{"body":"gm"}`, key)
	if first.ID == uuid.Nil || first.ID != retry.ID {
		t.Fatalf("one message got ids %s and %s", first.ID, retry.ID)
	}
	w.requireEvents("chat.message_posted")
}

func TestReactionsCountOncePerPersonAndUnreactRemovesOnlyMine(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	postID := w.newPost(ana)
	replyID := w.comment(ana, postID, "nice")
	targets := []string{"/v1/feed/" + postID.String(), "/v1/feed/comments/" + replyID.String()}
	require := func(viewer uuid.UUID, want ...reaction) {
		t.Helper()
		onPost := w.mustCall(viewer, "GET /v1/feed", "").Posts[0].Reactions
		onReply := w.mustCall(viewer, "GET /v1/feed/"+postID.String()+"/comments", "").Comments[0].Reactions
		if !slices.Equal(onPost, want) || !slices.Equal(onReply, want) {
			t.Fatalf("reactions %+v and %+v, want %+v", onPost, onReply, want)
		}
	}
	for _, target := range targets {
		for _, person := range []uuid.UUID{ana, ana, ben} {
			w.mustCall(person, "PUT "+target+"/reactions/heart", "")
		}
	}
	require(ana, reaction{"heart", 2, true})
	for _, target := range targets {
		for range 2 {
			w.mustCall(ana, "DELETE "+target+"/reactions/heart", "")
		}
	}
	require(ana, reaction{"heart", 1, false})
	w.requireEvents("comment.created", "reaction.added", "reaction.added", "reaction.added", "reaction.added",
		"reaction.removed", "reaction.removed")
}

func TestAnOutsiderCannotTouchAChatMessageThroughTheFeedRoutes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	message := w.say(ana, w.newCabal(ana), "secret").String()
	if got := w.call(ben, "PUT /v1/feed/comments/"+message+"/reactions/heart", ""); got.Code != "CommentNotFound" {
		t.Errorf("the reaction replied %d %q", got.Status, got.Code)
	}
	if got := w.call(ana, "DELETE /v1/feed/comments/"+message, ""); got.Code != "CommentNotFound" {
		t.Errorf("the delete replied %d %q", got.Status, got.Code)
	}
	body := fmt.Sprintf(`{"target_type":"comment","target_id":%q,"reason":"spam"}`, message)
	if got := w.call(ben, "POST /v1/reports", body); got.Code != "ReportTargetNotFound" {
		t.Errorf("the report replied %d %q", got.Status, got.Code)
	}
	w.mustCall(ana, "POST /v1/reports", body)
}

func TestUnreadCountsOnlyNewMessagesOfOthersAndNeverMovesBack(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	cabal := w.newCabal(ana, ben)
	first, second := w.say(ben, cabal, "one"), w.say(ben, cabal, "two")
	w.say(ana, cabal, "mine")
	require := func(want int) {
		t.Helper()
		if got := w.mustCall(ana, "GET /v1/cabals/"+cabal.String()+"/messages", ""); got.UnreadCount != want {
			t.Fatalf("%d unread, want %d", got.UnreadCount, want)
		}
	}
	seen := func(id uuid.UUID) {
		t.Helper()
		w.mustCall(ana, "POST /v1/cabals/"+cabal.String()+"/chat/seen", fmt.Sprintf(`{"message_id":%q}`, id))
	}
	require(2)
	seen(second)
	require(0)
	seen(first)
	require(0)
	w.say(ben, cabal, "three")
	require(1)
}

func TestTheFeedPagesWithoutGapsOrRepeatsWhenPostsShareATime(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	for range 5 {
		w.newPost(ana)
	}
	w.exec(`UPDATE feed_items SET created_at = '2027-01-01'`)
	all, cursor := w.feed(ana, ""), ""
	paged := make([]uuid.UUID, 0, len(all))
	for range 3 {
		page := w.mustCall(ana, "GET /v1/feed?limit=2&cursor="+cursor, "")
		for _, post := range page.Posts {
			paged = append(paged, post.ID)
		}
		cursor = page.NextCursor
	}
	if len(all) != 5 || !slices.Equal(all, paged) || cursor != "" {
		t.Fatalf("paged %v of %v, then %q", paged, all, cursor)
	}
}

func TestFollowingShowsOnlyPeopleTheViewerFollows(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	bens := w.newPost(ben)
	w.newPost(w.newUser("cat"))
	w.requireFeed(ana, "?tab=following")
	w.follow(ana, ben)
	w.requireFeed(ana, "?tab=following", bens)
}

func TestEachMuteHidesItsTargetUntilItIsLifted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, asset := w.newUser("ana"), w.newUser("ben"), w.newAsset()
	kept := w.newPost(w.newUser("cat"))
	w.happen("asset.price_moved", map[string]any{"asset_id": asset, "direction": "up", "change_bps": 520})
	move := w.feed(ana, "")[0]
	bens := w.newPost(ben)
	var cabal uuid.UUID
	w.scan(&cabal, `SELECT cabal_id FROM feed_items WHERE id = $1`, bens)
	for _, mute := range []struct {
		kind, target string
		shown        []uuid.UUID
	}{
		{"kind", "price_move", []uuid.UUID{bens, kept}},
		{"asset", asset.String(), []uuid.UUID{bens, kept}},
		{"cabal", cabal.String(), []uuid.UUID{move, kept}},
		{"user", ben.String(), []uuid.UUID{move, kept}},
		{"item", bens.String(), []uuid.UUID{move, kept}},
	} {
		for range 2 {
			w.mustCall(ana, "PUT /v1/me/feed-mutes",
				fmt.Sprintf(`{"target_type":%q,"target_id":%q}`, mute.kind, mute.target))
		}
		w.requireFeed(ana, "", mute.shown...)
		w.requireFeed(ben, "", bens, move, kept)
		w.mustCall(ana, "DELETE /v1/me/feed-mutes/"+mute.kind+"/"+mute.target, "")
		w.requireFeed(ana, "", bens, move, kept)
	}
}

func TestResolvingAReportRemovesTheCommentAndIsAuditedOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	commentID, reportID := w.reportedComment()
	admin := w.newAdmin()
	w.deliverOutbox("report.created")
	if w.gauge.open.Load() != 1 {
		t.Fatalf("the alert counts %d open reports", w.gauge.open.Load())
	}
	listed := w.mustCall(admin, "GET /v1/admin/reports", "").Reports
	if want := (report{reportID, "comment", commentID, "buy my coin"}); !slices.Equal(listed, []report{want}) {
		t.Fatalf("the open list reads %+v, want %+v", listed, want)
	}
	route, body := "POST /v1/admin/reports/"+reportID.String()+"/resolve", `{"reason":" spam ","remove_comment":true}`
	w.mustCall(admin, route, body)
	if got := w.call(admin, route, body); got.Code != "ReportNotFound" {
		t.Fatalf("a second resolve replied %d %q", got.Status, got.Code)
	}
	if left := w.mustCall(admin, "GET /v1/admin/reports", "").Reports; len(left) != 0 || w.gauge.open.Load() != 0 {
		t.Fatalf("still open: %+v, gauge %d", left, w.gauge.open.Load())
	}
	w.requireEvents("comment.created", "report.created", "comment.deleted", "admin.action", "admin.action")
	var audit []string
	w.scan(&audit, `SELECT array_agg(concat_ws(' ', payload ->> 'action', payload ->> 'target_type',
		payload ->> 'target_id', payload ->> 'reason') ORDER BY occurred_at) FROM events
		WHERE type = 'admin.action' AND actor_id = $1`, admin)
	if want := []string{
		"comment_remove comment " + commentID.String() + " spam",
		"report_resolve report " + reportID.String() + " spam",
	}; !slices.Equal(audit, want) {
		t.Fatalf("the audit reads %q, want %q", audit, want)
	}
}

func TestTheAlertEndsWhenTheLastTwoReportsAreResolvedAtOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin, ana, ben := w.newAdmin(), w.newUser("ana"), w.newUser("ben")
	for range 10 {
		for _, person := range []uuid.UUID{ana, ben} {
			w.exec(`INSERT INTO reports (reporter_id, user_id, reason) VALUES ($1, $2, 'spam')`, person, admin)
		}
		var wg sync.WaitGroup
		for _, report := range w.mustCall(admin, "GET /v1/admin/reports", "").Reports {
			key := w.newID().String()
			wg.Go(func() {
				route := "POST /v1/admin/reports/" + report.ID.String() + "/resolve"
				if got := w.send(t.Context(), admin, route, spamReason, key); got.Code != "" {
					t.Errorf("replied %d %s", got.Status, got.Code)
				}
			})
		}
		wg.Wait()
		if open := w.gauge.open.Load(); open != 0 {
			t.Fatalf("the alert still counts %d open reports", open)
		}
	}
}

func TestChatIsClosedToOutsidersAndBannedPeopleAndHidesBlockedParents(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat := w.newUser("ana"), w.newUser("ben"), w.newUser("cat")
	cabal := w.newCabal(ana, ben)
	chat := "/v1/cabals/" + cabal.String() + "/messages"
	message := w.say(ben, cabal, "secret")
	if got := w.call(cat, "GET "+chat, ""); got.Code != "NotCabalMember" || got.Comments != nil {
		t.Errorf("an outsider read the chat: %d %q", got.Status, got.Code)
	}
	w.block(ana, ben)
	if got := w.call(
		ana,
		"POST "+chat,
		fmt.Sprintf(`{"body":"hi","parent_id":%q}`, message),
	); got.Code != "ChatParentNotFound" {
		t.Errorf("a reply to a blocked person replied %d %q", got.Status, got.Code)
	}
	w.ban(ben)
	if got := w.call(ben, "DELETE "+chat+"/"+message.String(), ""); got.Code != "Unauthorized" {
		t.Errorf("a banned person's delete replied %d %q", got.Status, got.Code)
	}
}

func TestAReportStillClosesWhenTheAuthorAlreadyDeletedTheComment(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	commentID, reportID := w.reportedComment()
	w.exec(`UPDATE comments SET deleted_at = now(), deleted_by = author_id, deleted_by_kind = 'author'
		WHERE id = $1`, commentID)
	w.mustCall(w.newAdmin(), "POST /v1/admin/reports/"+reportID.String()+"/resolve",
		`{"reason":"spam","remove_comment":true}`)
	w.requireEvents("comment.created", "report.created", "admin.action")
}

func TestAnAdminCanRemoveAChatMessageAndOnlyAnAdminSeesReports(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	message := w.say(ana, w.newCabal(ana), "spam")
	w.mustCall(w.newAdmin(), "DELETE /v1/admin/comments/"+message.String(), spamReason)
	var kind string
	w.scan(&kind, `SELECT deleted_by_kind FROM comments WHERE id = $1`, message)
	if kind != "admin" {
		t.Fatalf("deleted by %s", kind)
	}
	if got := w.call(ana, "GET /v1/admin/reports", ""); got.Code != "AdminForbidden" {
		t.Fatalf("a member read the reports: %d %q", got.Status, got.Code)
	}
}

func TestARateLimitIsPerPersonAndEnds(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	postID := w.newPost(ana)
	for range 20 {
		w.comment(ana, postID, "nice")
	}
	w.comment(ben, postID, "nice")
	w.now = w.now.Add(time.Minute)
	w.comment(ana, postID, "nice")
}

func TestALiveChatTokenCoversOnlyThePersonsOwnCabals(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	cabal := w.newCabal(ana)
	w.newCabal(w.newUser("ben"))
	if got := w.mustCall(
		ana,
		"POST /v1/realtime/token",
		"",
	).Channels; !slices.Equal(
		got,
		[]string{"cabal:" + cabal.String()},
	) {
		t.Fatalf("the token opens %v", got)
	}
}

func TestEveryServedRouteIsInTheSpec(t *testing.T) {
	t.Parallel()
	file, err := os.Open("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	var specified []string
	path := ""
	for lines := bufio.NewScanner(file); lines.Scan(); {
		line := lines.Text()
		indent := len(line) - len(strings.TrimLeft(line, " "))
		name := strings.TrimSuffix(strings.TrimSpace(line), ":")
		switch {
		case indent == 2:
			path = name
		case indent == 4 && strings.HasPrefix(path, "/"):
			specified = append(specified, strings.ToUpper(name)+" "+path)
		}
	}
	for route := range social.New(social.Deps{}).Routes {
		if !slices.Contains(specified, route) {
			t.Errorf("openapi.yaml misses %s", route)
		}
	}
}

func requireCode(t *testing.T, err error, want errs.Code) {
	t.Helper()
	if errs.CodeOf(err) != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}
