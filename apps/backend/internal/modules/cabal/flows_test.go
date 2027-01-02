package cabal_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/app"
)

const noCabal = "00000000-0000-4000-8000-00000000dead"

func TestFlow02CreateCabalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	const route = "POST /v1/cabals"
	testOutcomes(t, "02", map[string]func(w *world) reply{
		"ok": func(w *world) reply { return w.create("open") },
		"InvalidInput": func(w *world) reply {
			w.signUp("ana")
			return w.call("ana", route, createBody("secret"))
		},
		"Unauthorized": func(w *world) reply { return w.call("stranger", route, createBody("open")) },
		"PrivyUnavailable": func(w *world) reply {
			w.signUp("ana")
			w.pots.IsDown = true
			return w.call("ana", route, createBody("open"))
		},
	})
}

func TestFlow03AccessEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	invite := func(w *world, who, cabalID, handle string) reply {
		return w.call(who, "POST /v1/cabals/"+cabalID+"/invites", `{"handle":"`+handle+`"}`)
	}
	testOutcomes(t, "03", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			made := w.create("open")
			ben := w.signUp("ben")
			invite(w, "ana", made.ID.String(), "ben")
			return w.call("ben", accessRoute("POST", made, ben)+"/decision", `{"is_accepted":true}`)
		},
		"InvalidInput": func(w *world) reply {
			made := w.create("request")
			return w.call("ana", accessRoute("POST", made, w.join("ben", made))+"/decision", `{}`)
		},
		"Unauthorized": func(w *world) reply { return invite(w, "stranger", noCabal, "ben") },
		"CabalNotFound": func(w *world) reply {
			w.signUp("ana")
			return invite(w, "ana", noCabal, "ben")
		},
		"CabalBanned": func(w *world) reply {
			made := w.create("open")
			w.signUp("ben")
			w.ban(made)
			return invite(w, "ana", made.ID.String(), "ben")
		},
		"UserNotFound": func(w *world) reply { return invite(w, "ana", w.create("open").ID.String(), "ben") },
		"AlreadyMember": func(w *world) reply {
			made := w.create("open")
			w.join("ben", made)
			return invite(w, "ana", made.ID.String(), "ben")
		},
		"RequestPending": func(w *world) reply {
			made := w.create("request")
			w.join("ben", made)
			return invite(w, "ana", made.ID.String(), "ben")
		},
		"NotCabalCreator": func(w *world) reply {
			made := w.create("open")
			w.join("ben", made)
			return invite(w, "ben", made.ID.String(), "ana")
		},
		"AccessRequestNotPending": func(w *world) reply {
			made := w.create("open")
			return w.call("ana", accessRoute("POST", made, w.signUp("ben"))+"/decision", `{"is_accepted":true}`)
		},
		"CannotRevokeAccess": func(w *world) reply {
			made := w.create("request")
			return w.call("ana", accessRoute("DELETE", made, w.join("ben", made)), "")
		},
		"InviteExpired": func(w *world) reply {
			made := w.create("open")
			ben := w.signUp("ben")
			invite(w, "ana", made.ID.String(), "ben")
			w.exec(`UPDATE cabal_members SET expires_at = now() WHERE status = 'invited'`)
			return w.call("ben", accessRoute("POST", made, ben)+"/decision", `{"is_accepted":true}`)
		},
	})
}

func accessRoute(method string, made reply, userID uuid.UUID) string {
	return method + " /v1/cabals/" + made.ID.String() + "/access-requests/" + userID.String()
}

func leaveRoute(made reply) string { return "DELETE /v1/cabals/" + made.ID.String() + "/members/me" }

func TestFlow04LeaveCabalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	leaveWith := func(stake app.Stake) func(w *world) reply {
		return func(w *world) reply {
			made := w.create("open")
			w.treasury.Held = stake
			return w.call("ana", leaveRoute(made), "")
		}
	}
	testOutcomes(t, "04", map[string]func(w *world) reply{
		"ok": leaveWith(app.Stake{MemberMicros: 9_999, PotMicros: 9_999}),
		"InvalidInput": func(w *world) reply {
			made := w.create("open")
			w.join("ben", made)
			return w.call("ana", leaveRoute(made), `{"successor_id":"`+w.signUp("cat").String()+`"}`)
		},
		"Unauthorized": func(w *world) reply { return w.call("stranger", leaveRoute(w.create("open")), "") },
		"NotCabalMember": func(w *world) reply {
			w.signUp("ben")
			return w.call("ben", leaveRoute(w.create("open")), "")
		},
		"LeaveHoldsShares":           leaveWith(app.Stake{MemberMicros: 10_000, PotMicros: 10_000}),
		"LeaveLastMemberPotNotEmpty": leaveWith(app.Stake{PotMicros: 10_000}),
		"PriceUnavailable": func(w *world) reply {
			w.treasury.IsPriced = false
			return w.call("ana", leaveRoute(w.create("open")), "")
		},
	})
}

func TestFlow26PauseEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	order := func(w *world, who, cabalID, verb, reason string) reply {
		return w.call(who, "POST /v1/admin/cabals/"+cabalID+"/"+verb, `{"reason":"`+reason+`"}`)
	}
	testOutcomes(t, "26", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			w.signUpAdmin()
			made := w.create("open")
			w.ok("admin", "POST /v1/admin/cabals/"+made.ID.String()+"/pause", `{"reason":"odd trades"}`)
			return order(w, "admin", made.ID.String(), "resume", "checked")
		},
		"ReasonRequired": func(w *world) reply {
			w.signUpAdmin()
			return order(w, "admin", w.create("open").ID.String(), "pause", " ")
		},
		"AdminForbidden": func(w *world) reply {
			return order(w, "ana", w.create("open").ID.String(), "pause", "odd trades")
		},
		"CabalNotFound": func(w *world) reply {
			w.signUpAdmin()
			return order(w, "admin", noCabal, "pause", "odd trades")
		},
		"AlreadyPaused": func(w *world) reply {
			w.signUpAdmin()
			made := w.create("open")
			order(w, "admin", made.ID.String(), "pause", "odd trades")
			return order(w, "admin", made.ID.String(), "pause", "odd trades")
		},
		"NoOpsPause": func(w *world) reply {
			w.signUpAdmin()
			return order(w, "admin", w.create("open").ID.String(), "resume", "checked")
		},
	})
}

func TestFlow29BanCabalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	ban := func(w *world, who, cabalID, reason string) reply {
		return w.call(who, "POST /v1/admin/cabals/"+cabalID+"/ban", `{"reason":"`+reason+`"}`)
	}
	testOutcomes(t, "29", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			w.signUpAdmin()
			return ban(w, "admin", w.create("open").ID.String(), "fraud")
		},
		"ReasonRequired": func(w *world) reply {
			w.signUpAdmin()
			return ban(w, "admin", w.create("open").ID.String(), "")
		},
		"AdminForbidden": func(w *world) reply { return ban(w, "ana", w.create("open").ID.String(), "fraud") },
		"CabalNotFound": func(w *world) reply {
			w.signUpAdmin()
			return ban(w, "admin", noCabal, "fraud")
		},
		"CabalNotActive": func(w *world) reply {
			made := w.create("open")
			w.ban(made)
			return ban(w, "admin", made.ID.String(), "fraud")
		},
	})
}

func TestFlow41JoinWithACodeEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	join := func(w *world, who, code string) reply {
		return w.call(who, "POST /v1/join-codes/"+code+"/join", "")
	}
	testOutcomes(t, "41", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			made := w.create("open")
			w.signUp("ben")
			if seen := w.ok(
				"ben",
				"GET /v1/join-codes/"+made.JoinCode,
				"",
			); seen.Name != "Tech bulls" ||
				seen.MemberCount != 1 {
				w.t.Errorf("the preview shows %+v", seen)
			}
			return join(w, "ben", made.JoinCode)
		},
		"Unauthorized": func(w *world) reply { return join(w, "stranger", w.create("open").JoinCode) },
		"JoinCodeUnknown": func(w *world) reply {
			w.signUp("ben")
			return join(w, "ben", "AAAAAAAA")
		},
		"CabalBanned": func(w *world) reply {
			made := w.create("open")
			w.signUp("ben")
			w.ban(made)
			if seen := w.call("ben", "GET /v1/join-codes/"+made.JoinCode, ""); seen.Code != "CabalBanned" {
				w.t.Errorf("the preview replied %q", seen.Code)
			}
			return join(w, "ben", made.JoinCode)
		},
		"AlreadyMember": func(w *world) reply { return join(w, "ana", w.create("request").JoinCode) },
		"RequestPending": func(w *world) reply {
			made := w.create("request")
			w.join("ben", made)
			return join(w, "ben", made.JoinCode)
		},
		"RateLimited": func(w *world) reply {
			made := w.create("open")
			w.signUp("ben")
			for range 10 {
				join(w, "ben", "AAAAAAAA")
			}
			return join(w, "ben", made.JoinCode)
		},
	})
}

func TestFlow42EditCabalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	edit := func(w *world, who, cabalID, body string) reply { return w.call(who, "PATCH /v1/cabals/"+cabalID, body) }
	picture := func(w *world, body string) reply {
		return w.call("ana", "PUT /v1/cabals/"+w.create("open").ID.String()+"/picture", body)
	}
	testOutcomes(t, "42", map[string]func(w *world) reply{
		"ok": func(w *world) reply { return picture(w, tinyPNG(w.t)) },
		"InvalidInput": func(w *world) reply {
			return edit(w, "ana", w.create("open").ID.String(), `{"max_trade_bps":10001}`)
		},
		"Unauthorized": func(w *world) reply { return edit(w, "stranger", noCabal, `{}`) },
		"CabalNotFound": func(w *world) reply {
			w.signUp("ana")
			return edit(w, "ana", noCabal, `{}`)
		},
		"NotCabalCreator": func(w *world) reply {
			made := w.create("open")
			w.join("ben", made)
			return edit(w, "ben", made.ID.String(), `{"name":"Ben's"}`)
		},
		"PhotoInvalid": func(w *world) reply { return picture(w, "<svg onload=alert(1)>") },
		"StorageUnavailable": func(w *world) reply {
			w.pictures.IsDown = true
			return picture(w, tinyPNG(w.t))
		},
	})
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	made := w.create("request")
	ben := w.join("ben", made)
	w.ok("ana", accessRoute("POST", made, ben)+"/decision", `{"is_accepted":true}`)
	w.ok("ana", "PATCH /v1/cabals/"+made.ID.String(), `{"threshold":"unanimous"}`)
	w.ok("ana", leaveRoute(made), "")
	w.requireMembers(made, "ana member removed, ben creator active")
	w.requireEvents("cabal.created", "cabal.access_requested", "cabal.access_decided", "cabal.member_joined",
		"cabal.updated", "cabal.member_left", "cabal.updated")
}
