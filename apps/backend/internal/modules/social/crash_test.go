//go:build faultpoints

package social_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

func TestARetryAfterACrashDoesEachThingOnce(t *testing.T) {
	t.Parallel()
	for name, flow := range map[string]struct {
		isPost bool
		start  func(w *world) (as uuid.UUID, route, body string)
		want   []string
	}{
		"20 follow": {true, func(w *world) (uuid.UUID, string, string) {
			return w.newUser("ana"), "POST /v1/users/" + w.newUser("ben").String() + "/follow", `{"source":"feed"}`
		}, []string{"follow.created"}},
		"20a block": {true, func(w *world) (uuid.UUID, string, string) {
			ana, ben := w.newUser("ana"), w.newUser("ben")
			w.follow(ben, ana)
			return ana, "POST /v1/users/" + ben.String() + "/block", ""
		}, []string{"follow.created", "follow.removed", "block.created"}},
		"20a report": {true, func(w *world) (uuid.UUID, string, string) {
			return w.newUser("ana"), "POST /v1/reports",
				fmt.Sprintf(`{"target_type":"user","target_id":%q,"reason":"abuse"}`, w.newUser("ben"))
		}, []string{"report.created"}},
		"21 comment": {true, func(w *world) (uuid.UUID, string, string) {
			ana := w.newUser("ana")
			return ana, "POST /v1/feed/" + w.newPost(ana).String() + "/comments", `{"body":"nice"}`
		}, []string{"comment.created"}},
		"21b react": {false, func(w *world) (uuid.UUID, string, string) {
			ana := w.newUser("ana")
			return ana, "PUT /v1/feed/" + w.newPost(ana).String() + "/reactions/heart", ""
		}, []string{"reaction.added"}},
		"22 chat": {true, func(w *world) (uuid.UUID, string, string) {
			ana := w.newUser("ana")
			return ana, "POST /v1/cabals/" + w.newCabal(ana).String() + "/messages", `{"body":"gm"}`
		}, []string{"chat.message_posted"}},
		"46 resolve": {true, func(w *world) (uuid.UUID, string, string) {
			_, reportID := w.reportedComment()
			return w.newAdmin(), "POST /v1/admin/reports/" + reportID.String() + "/resolve",
				`{"reason":"spam","remove_comment":true}`
		}, []string{"comment.created", "report.created", "comment.deleted", "admin.action", "admin.action"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			as, route, body := flow.start(w)
			var before int
			w.scan(&before, `SELECT count(*) FROM events`)
			hit := 1
			if flow.isPost {
				hit = 2
			}
			ctx, fuse := faultpoint.Arm(t.Context(), faultpoint.BeforeCommit, hit)
			got := w.send(ctx, as, route, body, w.newID().String())
			if got.Status != http.StatusInternalServerError || !fuse.IsBlown() {
				t.Fatalf("the crash replied %d %s", got.Status, got.Code)
			}
			var after int
			w.scan(&after, `SELECT count(*) FROM events`)
			if after != before {
				t.Fatalf("the crash left %d events behind", after-before)
			}
			w.mustCall(as, route, body)
			w.requireEvents(flow.want...)
		})
	}
}
