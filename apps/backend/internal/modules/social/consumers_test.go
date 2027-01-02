package social_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (w *world) deliverTwice(eventType string, payload map[string]any) {
	w.t.Helper()
	event := w.event(eventType, payload)
	for range 2 {
		if err := w.deliver(event); err != nil {
			w.t.Fatal(err)
		}
	}
}

func TestAProposalStaysOnePostHoweverManyEventsMoveIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	cabal := w.newCabal(ana)
	proposal, postID := w.propose(cabal, ana)
	for _, moved := range []string{
		"vote.cast", "proposal.passed", "proposal.failed", "proposal.expired", "proposal.withdrawn", "proposal.voided",
		"proposal.executed", "proposal.execution_blocked",
	} {
		w.deliverTwice(moved, map[string]any{"proposal_id": proposal, "cabal_id": cabal})
	}
	posts := w.mustCall(ana, "GET /v1/feed", "").Posts
	if len(posts) != 1 || posts[0].ID != postID || posts[0].Actor.ID != ana || posts[0].Cabal.ID != cabal ||
		posts[0].Proposal["status"] != "open" || posts[0].Proposal["side"] != "buy" ||
		posts[0].Proposal["amount"] != "5000000" || posts[0].Proposal["yes"] != nil || w.proposals.askedBy != ana {
		t.Fatalf("the feed reads %+v", posts)
	}
	w.proposals.totals = &governance.Totals{Yes: 2, No: 1}
	card := w.mustCall(ana, "GET /v1/feed", "").Posts[0].Proposal
	if card["yes"] != 2.0 || card["no"] != 1.0 {
		t.Fatalf("after the vote the card reads %+v", card)
	}
}

func TestAProposalMovedBeforeItWasCreatedStillGetsItsProposer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, asset, proposal := w.newUser("ana"), w.newAsset(), w.newID()
	cabal := w.newCabal(ana)
	trade := map[string]any{"swap_id": w.newID(), "cabal_id": cabal, "proposal_id": proposal, "asset": "mint"}
	requireCode(t, w.deliver(w.event("trade.confirmed", trade)), errs.Unavailable)
	w.happen("vote.cast", map[string]any{"proposal_id": proposal, "cabal_id": cabal})
	w.requireFeed(ana, "")
	var unnamed uuid.UUID
	w.scan(&unnamed, `SELECT id FROM feed_items`)
	if got := w.call(ana, "GET /v1/feed/"+unnamed.String()+"/comments", ""); got.Code != "FeedItemNotFound" {
		t.Errorf("a post nobody can block yet replied %d %q", got.Status, got.Code)
	}
	w.happen("proposal.created", map[string]any{
		"proposal_id": proposal, "cabal_id": cabal, "proposer_id": ana, "asset_id": asset,
	})
	w.deliverTwice("trade.confirmed", trade)
	posts := w.mustCall(ana, "GET /v1/feed", "").Posts
	if len(posts) != 2 || posts[0].Kind != "trade" || posts[0].Actor.ID != ana || posts[0].Trade["side"] != "buy" ||
		posts[1].Kind != "proposal" || posts[1].Actor.ID != ana {
		t.Fatalf("the feed reads %+v", posts)
	}
}

func TestEachOutcomeIsToldOnceInTheProposalThread(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	cabal := w.newCabal(ana)
	proposal, postID := w.propose(cabal, ana)
	moved := map[string]any{"proposal_id": proposal, "cabal_id": cabal}
	trade := map[string]any{"swap_id": w.newID(), "cabal_id": cabal, "proposal_id": proposal, "asset": "mint"}
	w.newAsset()
	w.deliverTwice("proposal.failed", moved)
	w.deliverTwice("proposal.expired", moved)
	w.deliverTwice("trade.failed", trade)
	w.deliverTwice("trade.confirmed", trade)
	thread := w.mustCall(ana, "GET /v1/feed/"+postID.String()+"/comments", "").Comments
	told := make([]string, 0, len(thread))
	for _, line := range thread {
		told = append(told, line.SystemOutcome)
	}
	want := []string{"trade_confirmed", "trade_failed", "proposal_expired", "proposal_failed"}
	if !slices.Equal(told, want) {
		t.Fatalf("the thread tells %q, want %q", told, want)
	}
}

func TestASaleForACashOutIsNotPostedToEveryone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	sale := map[string]any{
		"swap_id":   w.newID(),
		"cabal_id":  w.newCabal(ana),
		"parent_id": w.newID(),
		"asset":     "mint",
	}
	w.happen("trade.confirmed", sale)
	w.happen("trade.failed", sale)
	w.requireFeed(ana, "")
}

func TestReplayedJoinsAndPriceMovesPostOnceAndARejoinPostsAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	joined := map[string]any{"cabal_id": w.newCabal(ana), "user_id": ana}
	w.deliverTwice("cabal.member_joined", joined)
	w.deliverTwice("cabal.member_joined", joined)
	w.deliverTwice(
		"asset.price_moved",
		map[string]any{"asset_id": w.newAsset(), "direction": "down", "change_bps": -725},
	)
	posts := w.mustCall(ana, "GET /v1/feed", "").Posts
	if len(posts) != 3 || posts[2].Kind != "member_joined" || posts[2].Actor.ID != ana ||
		posts[0].PriceMove["direction"] != "down" || posts[0].PriceMove["change_bps"] != -725.0 {
		t.Fatalf("the feed reads %+v", posts)
	}
}

func TestABannedCabalLeavesTheFeedEvenWhenItsEventsComeLate(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	cabal := w.newCabal(ana)
	_, early := w.propose(cabal, ana)
	w.exec(`UPDATE cabals SET status = 'winding_down', banned_at = now(), wind_down_started_at = now()`)
	w.requireFeed(ana, "")
	if got := w.call(ana, "GET /v1/feed/"+early.String()+"/comments", ""); got.Code != "FeedItemNotFound" {
		t.Errorf("before the consumer ran, the thread replied %d %q", got.Status, got.Code)
	}
	w.happen("cabal.banned", map[string]any{"cabal_id": cabal})
	_, late := w.propose(cabal, ana)
	w.requireFeed(ana, "")
	for _, id := range []uuid.UUID{early, late} {
		if got := w.call(ana, "PUT /v1/feed/"+id.String()+"/reactions/heart", ""); got.Code != "FeedItemNotFound" {
			t.Errorf("a hidden post replied %d %q", got.Status, got.Code)
		}
	}
}

func TestAnEventWithoutItsIdsIsRefusedInsteadOfPostingABlankCard(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	cabal := w.newCabal(w.newUser("ana"))
	for _, eventType := range []string{"cabal.created", "cabal.member_joined", "proposal.created", "vote.cast"} {
		requireCode(t, w.deliver(w.event(eventType, map[string]any{"cabal_id": cabal})), errs.InvalidInput)
	}
	newer := w.event("cabal.created", map[string]any{})
	newer.Version = 2
	requireCode(t, w.deliver(newer), errs.InvalidInput)
}

func TestALiveMessageGoesOnlyToItsCabalAndADeletedOneIsNotSent(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	cabal := w.newCabal(ana)
	message := w.say(ana, cabal, "gm")
	w.deliverOutbox("chat.message_posted")
	if len(w.ably.published) != 1 {
		t.Fatalf("published %d times", len(w.ably.published))
	}
	got := w.ably.published[0]
	if got.channel != "cabal:"+cabal.String() || got.id != message.String() || len(got.body) != 1 ||
		got.body["message_id"] != message.String() {
		t.Fatalf("published %+v", got)
	}
	w.mustCall(ana, fmt.Sprintf("DELETE /v1/cabals/%s/messages/%s", cabal, message), "")
	w.deliverOutbox("chat.message_posted")
	if len(w.ably.published) != 1 {
		t.Fatal("a deleted message was sent")
	}
	w.say(ana, cabal, "again")
	w.ably.isDown = true
	var again uuid.UUID
	w.scan(&again, `SELECT id FROM comments WHERE deleted_at IS NULL`)
	err := w.deliver(w.event("chat.message_posted", map[string]any{"message_id": again, "cabal_id": cabal}))
	if !errs.IsRetryable(err) {
		t.Fatalf("an Ably outage is not retried: %v", err)
	}
}

func TestSomeoneWhoLeavesOrIsDeletedLosesLiveChat(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben := w.newUser("ana"), w.newUser("ben")
	w.happen("cabal.member_left", map[string]any{"cabal_id": w.newCabal(ana), "user_id": ana})
	w.happen("user.deleted", map[string]any{"user_id": ben})
	if len(w.ably.revoked) != 2 || w.ably.revoked[0] != ana || w.ably.revoked[1] != ben {
		t.Fatalf("revoked %v", w.ably.revoked)
	}
}
