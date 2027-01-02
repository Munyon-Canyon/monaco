package social_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const spamReason = `{"reason":"spam"}`

func (w *world) ban(id uuid.UUID) { w.exec(`UPDATE users SET banned_at = now() WHERE id = $1`, id) }

func TestFlow20FollowEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	follow := func(w *world, as, who uuid.UUID) reply {
		return w.call(as, "POST /v1/users/"+who.String()+"/follow", `{"source":"profile"}`)
	}
	testOutcomes(t, "20", map[string]func(w *world) reply{
		"ok": func(w *world) reply { return follow(w, w.newUser("ana"), w.newUser("ben")) },
		"CannotFollowSelf": func(w *world) reply {
			ana := w.newUser("ana")
			return follow(w, ana, ana)
		},
		"UserNotFound": func(w *world) reply { return follow(w, w.newUser("ana"), w.newID()) },
		"UserBanned": func(w *world) reply {
			ben := w.newUser("ben")
			w.ban(ben)
			return follow(w, w.newUser("ana"), ben)
		},
		"FollowBlocked": func(w *world) reply {
			ana, ben := w.newUser("ana"), w.newUser("ben")
			w.mustCall(ben, "POST /v1/users/"+ana.String()+"/block", "")
			return follow(w, ana, ben)
		},
		"Unauthorized": func(w *world) reply { return follow(w, uuid.Nil, w.newUser("ben")) },
	})
}

func TestFlow20aBlockAndReportEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	block := func(w *world, as, who uuid.UUID) reply {
		return w.call(as, "POST /v1/users/"+who.String()+"/block", "")
	}
	report := func(w *world, as uuid.UUID, kind string, target uuid.UUID) reply {
		body := fmt.Sprintf(`{"target_type":%q,"target_id":%q,"reason":"spam"}`, kind, target)
		return w.call(as, "POST /v1/reports", body)
	}
	testOutcomes(t, "20a", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			ana, ben := w.newUser("ana"), w.newUser("ben")
			w.mustCall(ana, "POST /v1/users/"+ben.String()+"/block", "")
			return report(w, ana, "user", ben)
		},
		"CannotBlockSelf": func(w *world) reply {
			ana := w.newUser("ana")
			return block(w, ana, ana)
		},
		"UserNotFound":         func(w *world) reply { return block(w, w.newUser("ana"), w.newID()) },
		"ReportTargetNotFound": func(w *world) reply { return report(w, w.newUser("ana"), "cabal", w.newID()) },
		"RateLimited": func(w *world) reply {
			ana, ben := w.newUser("ana"), w.newUser("ben")
			for range 10 {
				if got := report(w, ana, "user", ben); got.Code != "" {
					return got
				}
			}
			return report(w, ana, "user", ben)
		},
		"Unauthorized": func(w *world) reply { return block(w, uuid.Nil, w.newUser("ben")) },
	})
}

func TestFlow21CommentEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	comment := func(w *world, as, postID uuid.UUID, body string) reply {
		return w.call(as, "POST /v1/feed/"+postID.String()+"/comments", body)
	}
	remove := func(w *world, as, id uuid.UUID) reply {
		return w.call(as, "DELETE /v1/feed/comments/"+id.String(), "")
	}
	testOutcomes(t, "21", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			ana := w.newUser("ana")
			return remove(w, ana, w.comment(ana, w.newPost(ana), "nice"))
		},
		"InvalidInput": func(w *world) reply {
			ana := w.newUser("ana")
			return comment(w, ana, w.newPost(ana), `{"body":"  "}`)
		},
		"FeedItemNotFound": func(w *world) reply {
			return comment(w, w.newUser("ana"), w.newID(), `{"body":"nice"}`)
		},
		"CommentNotFound": func(w *world) reply { return remove(w, w.newUser("ana"), w.newID()) },
		"CommentNotAuthor": func(w *world) reply {
			ana := w.newUser("ana")
			return remove(w, w.newUser("ben"), w.comment(ana, w.newPost(ana), "nice"))
		},
		"CommentParentMismatch": func(w *world) reply {
			ana := w.newUser("ana")
			elsewhere := w.comment(ana, w.newPost(ana), "nice")
			return comment(w, ana, w.newPost(ana), fmt.Sprintf(`{"body":"yes","parent_id":%q}`, elsewhere))
		},
		"CommentMembersOnly": func(w *world) reply {
			ana := w.newUser("ana")
			_, postID := w.propose(w.newCabal(ana), ana)
			return comment(w, w.newUser("ben"), postID, `{"body":"let me in"}`)
		},
		"Unauthorized": func(w *world) reply {
			ana := w.newUser("ana")
			postID := w.newPost(ana)
			w.ban(ana)
			return comment(w, ana, postID, `{"body":"nice"}`)
		},
		"RateLimited": func(w *world) reply {
			ana := w.newUser("ana")
			postID := w.newPost(ana)
			for range 20 {
				w.comment(ana, postID, "nice")
			}
			return comment(w, ana, postID, `{"body":"nice"}`)
		},
	})
}

func TestFlow21bReactEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	react := func(w *world, as uuid.UUID, path string, emoji string) reply {
		return w.call(as, "PUT /v1/feed/"+path+"/reactions/"+emoji, "")
	}
	testOutcomes(t, "21b", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			ana := w.newUser("ana")
			return react(w, ana, w.newPost(ana).String(), "heart")
		},
		"InvalidInput": func(w *world) reply {
			ana := w.newUser("ana")
			return react(w, ana, w.newPost(ana).String(), "skull")
		},
		"FeedItemNotFound": func(w *world) reply { return react(w, w.newUser("ana"), w.newID().String(), "heart") },
		"CommentNotFound": func(w *world) reply {
			return react(w, w.newUser("ana"), "comments/"+w.newID().String(), "heart")
		},
		"Unauthorized": func(w *world) reply { return react(w, uuid.Nil, w.newID().String(), "heart") },
		"RateLimited": func(w *world) reply {
			ana := w.newUser("ana")
			postID := w.newPost(ana).String()
			for range 60 {
				if got := react(w, ana, postID, "heart"); got.Code != "" {
					return got
				}
			}
			return react(w, ana, postID, "heart")
		},
	})
}

func TestFlow22ChatEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	post := func(w *world, as, cabal uuid.UUID, body string) reply {
		return w.call(as, "POST /v1/cabals/"+cabal.String()+"/messages", body)
	}
	replyTo := func(w *world, as, cabal, parent uuid.UUID) reply {
		return post(w, as, cabal, fmt.Sprintf(`{"body":"yes","parent_id":%q}`, parent))
	}
	remove := func(w *world, as, cabal, id uuid.UUID) reply {
		return w.call(as, "DELETE /v1/cabals/"+cabal.String()+"/messages/"+id.String(), "")
	}
	testOutcomes(t, "22", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			ana := w.newUser("ana")
			cabal := w.newCabal(ana)
			return remove(w, ana, cabal, w.say(ana, cabal, "gm"))
		},
		"NotCabalMember": func(w *world) reply {
			return post(w, w.newUser("ben"), w.newCabal(w.newUser("ana")), `{"body":"gm"}`)
		},
		"ChatParentNotFound": func(w *world) reply {
			ana := w.newUser("ana")
			return replyTo(w, ana, w.newCabal(ana), w.say(ana, w.newCabal(ana), "another chat"))
		},
		"ChatParentIsReply": func(w *world) reply {
			ana := w.newUser("ana")
			cabal := w.newCabal(ana)
			return replyTo(w, ana, cabal, replyTo(w, ana, cabal, w.say(ana, cabal, "gm")).ID)
		},
		"ChatBodyInvalid": func(w *world) reply {
			ana := w.newUser("ana")
			return post(w, ana, w.newCabal(ana), fmt.Sprintf(`{"body":%q}`, strings.Repeat("é", 2001)))
		},
		"ChatMessageNotFound": func(w *world) reply {
			ana := w.newUser("ana")
			return remove(w, ana, w.newCabal(ana), w.say(ana, w.newCabal(ana), "another chat"))
		},
		"ChatMessageNotOwned": func(w *world) reply {
			ana, ben := w.newUser("ana"), w.newUser("ben")
			cabal := w.newCabal(ana, ben)
			return remove(w, ben, cabal, w.say(ana, cabal, "gm"))
		},
		"Unauthorized": func(w *world) reply {
			ana := w.newUser("ana")
			cabal := w.newCabal(ana)
			w.ban(ana)
			return post(w, ana, cabal, `{"body":"gm"}`)
		},
	})
}

func TestFlow44ReadFeedEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "44", map[string]func(w *world) reply{
		"ok":           func(w *world) reply { return w.call(w.newUser("ana"), "GET /v1/feed?tab=following", "") },
		"InvalidInput": func(w *world) reply { return w.call(w.newUser("ana"), "GET /v1/feed?cursor=forged", "") },
		"Unauthorized": func(w *world) reply { return w.call(uuid.Nil, "GET /v1/feed", "") },
	})
}

func TestFlow45MuteEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	mute := func(w *world, as uuid.UUID, kind, target string) reply {
		return w.call(as, "PUT /v1/me/feed-mutes", fmt.Sprintf(`{"target_type":%q,"target_id":%q}`, kind, target))
	}
	testOutcomes(t, "45", map[string]func(w *world) reply{
		"ok":           func(w *world) reply { return mute(w, w.newUser("ana"), "kind", "price_move") },
		"InvalidInput": func(w *world) reply { return mute(w, w.newUser("ana"), "cabal", w.newID().String()) },
		"Unauthorized": func(w *world) reply { return mute(w, uuid.Nil, "kind", "price_move") },
		"RateLimited": func(w *world) reply {
			ana := w.newUser("ana")
			for range 60 {
				if got := mute(w, ana, "kind", "trade"); got.Code != "" {
					return got
				}
			}
			return mute(w, ana, "kind", "trade")
		},
	})
}

func TestFlow46ModerateEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	resolve := func(w *world, as, id uuid.UUID, body string) reply {
		return w.call(as, "POST /v1/admin/reports/"+id.String()+"/resolve", body)
	}
	testOutcomes(t, "46", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			_, reportID := w.reportedComment()
			return resolve(w, w.newAdmin(), reportID, `{"reason":"spam","remove_comment":true}`)
		},
		"ReasonRequired": func(w *world) reply { return resolve(w, w.newAdmin(), w.newID(), `{"reason":" "}`) },
		"AdminForbidden": func(w *world) reply { return resolve(w, w.newUser("ana"), w.newID(), spamReason) },
		"ReportNotFound": func(w *world) reply { return resolve(w, w.newAdmin(), w.newID(), spamReason) },
		"CommentNotFound": func(w *world) reply {
			return w.call(w.newAdmin(), "DELETE /v1/admin/comments/"+w.newID().String(), spamReason)
		},
	})
}

func (w *world) reportedComment() (commentID, reportID uuid.UUID) {
	w.t.Helper()
	ana := w.newUser("ana")
	commentID = w.comment(ana, w.newPost(ana), "buy my coin")
	w.mustCall(w.newUser("ben"), "POST /v1/reports",
		fmt.Sprintf(`{"target_type":"comment","target_id":%q,"reason":"spam","note":"an ad"}`, commentID))
	w.scan(&reportID, `SELECT id FROM reports`)
	return commentID, reportID
}
