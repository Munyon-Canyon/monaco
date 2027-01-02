package governance_test

import (
	"bufio"
	"math/big"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestTheOnlyVotersProposalPassesAtOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	if got := w.ok(w.propose("ana")); got.Status != contract.Passed {
		t.Fatalf("the proposal is %s and nobody is left to vote", got.Status)
	}
	w.requireEvents("proposal.created", "proposal.passed")
}

func TestARetryAfterTheStoredReplyIsGoneDoesNotProposeTwice(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	key := w.newKey()
	first := w.ok(w.proposeWith("ana", w.order("buy", dollar), key))
	w.exec(`DELETE FROM idempotency_keys`)
	w.pot.Treasury = nil
	retry := w.ok(w.proposeWith("ana", w.order("buy", dollar), key))
	if retry.ID != first.ID || retry.Amount != "1000000" {
		t.Fatalf("the retry opened %+v after %+v", retry, first)
	}
	w.requireEvents("proposal.created", "proposal.passed")
}

func TestTwoRunsOfOneRequestMakeOneProposal(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	key := w.newKey()
	w.onQuote = func() {
		w.onQuote = nil
		w.exec(`DELETE FROM idempotency_keys`)
		w.ok(w.proposeWith("ana", w.order("buy", dollar), key))
	}
	w.ok(w.proposeWith("ana", w.order("buy", dollar), key))
	w.requireEvents("proposal.created", "proposal.passed")
}

func TestABanDuringTheQuoteStopsTheProposal(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	w.onQuote = func() { w.ban("ana") }
	if got := w.propose("ana"); got.Code != "Unauthorized" {
		t.Fatalf("replied %d %q", got.HTTPStatus, got.Code)
	}
	w.requireEvents()
}

func TestABanWhileAVoteWaitsStopsTheVote(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	proposal := w.proposed("ana")
	route, key := "POST /v1/proposals/"+proposal.String()+"/votes", w.newKey()
	done := make(chan reply, 1)
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT 1 FROM proposals WHERE id = $1 FOR UPDATE`, proposal); err != nil {
			return err
		}
		go func() { done <- w.send(t.Context(), "ben", route, `{"choice":"yes"}`, key) }()
		if err := w.untilBlocked("transactionid", "tuple"); err != nil {
			return err
		}
		w.ban("ben")
		return nil
	}))
	if got := <-done; got.Code != "Unauthorized" {
		t.Fatalf("the banned person's vote replied %d %q", got.HTTPStatus, got.Code)
	}
	w.requireStatus(proposal, contract.Open)
}

func TestAProposalKeepsTheRulesItStartedWith(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "cat")
	w.rules = cabal.Rules{Threshold: cabal.Unanimous, ProposalExpirySeconds: 86_400, SlippageBps: 50, MaxTradeBps: 4000}
	proposal := w.proposed("ana")
	w.rules = cabal.Rules{ProposalExpirySeconds: 3600, SlippageBps: 100, MaxTradeBps: 5000}
	w.ok(w.vote("ben", proposal, "yes"))
	w.requireStatus(proposal, contract.Open)
	w.ok(w.vote("cat", proposal, "yes"))
	got, err := w.module.Proposals.Proposal(t.Context(), w.uow, proposal)
	w.must(err)
	if got.Status != contract.Passed || got.ThresholdVotes != 3 || got.SlippageBps != 50 ||
		got.MaxTradeBps != 4000 || got.ExpiresAt.Sub(got.CreatedAt) != 24*time.Hour {
		t.Fatalf("the proposal reads %+v", got)
	}
}

func TestASellIsCappedByItsMarkValueNotItsUnits(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	w.rules.MaxTradeBps = 2000
	w.ok(w.proposeWith("ana", w.order("sell", 100_000_000), w.newKey()))
	if got := w.proposeWith("ana", w.order("sell", 100_000_001), w.newKey()); got.Code != "OverTradeCap" {
		t.Fatalf("a sell just over 20%% of a $1000 pot replied %q", got.Code)
	}
}

func TestVotesAtTheSameMomentCloseTheProposalOnce(t *testing.T) {
	t.Parallel()
	people := []string{"ana", "ben", "cat", "dan", "eve", "fay", "gus"}
	w := newWorld(t, people...)
	proposal := w.proposed("ana")
	var wg sync.WaitGroup
	for i, name := range people[1:] {
		route := "POST /v1/proposals/" + proposal.String() + "/votes"
		keys := []string{w.newKey(), w.newKey()}
		for _, key := range keys {
			wg.Go(func() {
				choice := `{"choice":"yes"}`
				if i == 0 {
					choice = `{"choice":"no"}`
				}
				w.send(t.Context(), name, route, choice, key)
			})
		}
	}
	wg.Wait()
	w.requireStatus(proposal, contract.Passed)
	card, err := w.module.Proposals.Card(t.Context(), w.uow, proposal, w.users["ana"])
	w.must(err)
	if passed, cast := w.countEvents("proposal.passed"), w.countEvents("vote.cast"); passed != 1 ||
		cast != int(card.VotedCount)-1 || card.Totals.Yes != 4 {
		t.Fatalf("%d passed and %d cast events for %+v", passed, cast, card)
	}
}

func TestAVoteIsFinalAndARepeatReturnsIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "cat", "dan")
	proposal := w.proposed("ana")
	w.ok(w.vote("ben", proposal, "yes"))
	if got := w.ok(w.vote("ben", proposal, "no")); *got.MyChoice != "yes" || got.Totals.Yes != 2 {
		t.Fatalf("the second vote returned %+v", got)
	}
	w.ok(w.vote("cat", proposal, "yes"))
	if got := w.ok(w.vote("cat", proposal, "yes")); got.Status != contract.Passed {
		t.Fatalf("repeating the deciding vote returned %+v", got)
	}
	w.requireEvents("proposal.created", "vote.cast", "vote.cast", "proposal.passed")
}

func TestTotalsReachOnlyThoseWhoVotedUntilTheClose(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "cat", "dan", "eve")
	w.nonVoters = append(w.nonVoters, w.users["eve"])
	proposal := w.proposed("ana")
	w.ok(w.vote("ben", proposal, "no"))
	for who, canSee := range map[string]bool{"ana": true, "ben": true, "cat": false, "eve": false} {
		got := w.ok(w.votes(who, proposal))
		if got.VotedCount != 2 || (got.Totals != nil) != canSee || got.Votes != nil {
			t.Errorf("while open, %s sees %+v", who, got)
		}
	}
	card, err := w.module.Proposals.Card(t.Context(), w.uow, proposal, uuid.Nil)
	w.must(err)
	if card.VotedCount != 2 || card.Totals != nil {
		t.Errorf("while open, a stranger's feed card holds %+v", card)
	}
	w.ok(w.vote("cat", proposal, "no"))
	for _, who := range []string{"ana", "dan", "eve"} {
		got := w.ok(w.votes(who, proposal))
		names := map[string]string{}
		for _, vote := range got.Votes {
			names[vote.DisplayName] = vote.Choice
		}
		if got.Status != contract.Failed || *got.Totals != (contract.Totals{Yes: 1, No: 2}) ||
			len(names) != 3 || names["ana"] != "yes" || names["ben"] != "no" || names["cat"] != "no" {
			t.Errorf("after the close, %s sees %+v", who, got)
		}
	}
	w.outsiders = append(w.outsiders, w.users["dan"])
	if got := w.votes("dan", proposal); got.Code != "NotCabalMember" {
		t.Errorf("a person who left reads the votes: %+v", got)
	}
	w.requireEvents("proposal.created", "vote.cast", "vote.cast", "proposal.failed")
}

func TestAProposalPastItsExpiryTakesNoVoteAndExpiresOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	late, live := w.proposed("ana"), w.proposed("ben")
	w.pastExpiry(late)
	if got := w.vote("ben", late, "yes"); got.Code != "ProposalClosed" {
		t.Fatalf("a late vote replied %d %q", got.HTTPStatus, got.Code)
	}
	for range 2 {
		w.must(w.module.Pollers["governance.proposal_expiry"].Run(t.Context()))
	}
	w.requireStatus(late, contract.Expired)
	w.requireStatus(live, contract.Open)
	w.requireEvents("proposal.created", "proposal.created", "proposal.expired")
}

func TestARepeatedWithdrawSaysDoneAndEmitsOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben")
	proposal := w.proposed("ana")
	w.ok(w.withdraw("ana", proposal))
	w.ok(w.withdraw("ana", proposal))
	w.requireEvents("proposal.created", "proposal.withdrawn")
}

func TestAVoidIsAuditedAndCoversAPassedProposal(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "admin")
	proposal := w.proposed("ana")
	w.ok(w.vote("ben", proposal, "yes"))
	w.ok(w.void("admin", proposal, " wrong stock "))
	w.requireStatus(proposal, contract.Voided)
	w.requireEvents("proposal.created", "vote.cast", "proposal.passed", "proposal.voided", "admin.action")
	var isAudited bool
	w.must(w.uow.QueryRow(t.Context(), `SELECT actor_kind = 'admin' AND actor_id = $1
		AND payload @> '{"reason":"wrong stock","before":{"status":"passed"}}'
		AND (payload ->> 'action')::admin_action_kind = 'proposal_void'
		AND (payload ->> 'target_type')::admin_target_kind = 'proposal'
		FROM events WHERE type = 'admin.action'`, w.users["admin"]).Scan(&isAudited))
	if !isAudited {
		t.Fatal("the audit row cannot be written from the event")
	}
}

func TestAnotherProposalsSwapDoesNotBlockAVoid(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "admin")
	trading, waiting := w.proposed("ana"), w.proposed("ana")
	w.liveSwapOf = trading
	w.ok(w.void("admin", waiting, "wrong stock"))
	w.requireStatus(waiting, contract.Voided)
}

func TestAVoidStopsWhenTradingCannotSayIfASwapIsLive(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "admin")
	proposal := w.proposed("ana")
	w.swapErr = errs.New(errs.Unavailable, "trading is down")
	if got := w.void("admin", proposal, "wrong stock"); got.Code != "Unavailable" {
		t.Fatalf("replied %d %q", got.HTTPStatus, got.Code)
	}
	w.requireStatus(proposal, contract.Passed)
}

func TestAVoidWaitsForTradingToReleaseTheCabal(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "admin")
	proposal := w.proposed("ana")
	done := make(chan reply, 1)
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if err := tx.Lock(t.Context(), db.CabalLock, w.cabal); err != nil {
			return err
		}
		route := "POST /v1/admin/proposals/" + proposal.String() + "/void"
		key := w.newKey()
		go func() { done <- w.send(t.Context(), "admin", route, `{"reason":"wrong stock"}`, key) }()
		if err := w.untilBlocked("advisory"); err != nil {
			return err
		}
		w.liveSwapOf = proposal
		return nil
	}))
	if got := <-done; got.Code != "LiveSwapExists" {
		t.Fatalf("the void did not see the swap trading had just opened: %+v", got)
	}
}

func TestABanVoidsOnlyThatPersonsOpenProposals(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "cat")
	open, passed, other := w.proposed("ana"), w.proposed("ana"), w.proposed("ben")
	w.ok(w.vote("ben", passed, "yes"))
	banned := identity.UserAccountStatusChanged{UserID: w.users["ana"], Standing: identity.Banned}
	w.must(w.deliver("governance.ban_voids", banned.EventType(), banned))
	w.requireStatus(open, contract.Open)
	w.ban("ana")
	for range 2 {
		w.must(w.deliver("governance.ban_voids", banned.EventType(), banned))
	}
	w.requireStatus(open, contract.Voided)
	w.requireStatus(passed, contract.Passed)
	w.requireStatus(other, contract.Open)
	if got := w.countEvents("proposal.voided"); got != 1 {
		t.Fatalf("%d void events", got)
	}
}

func TestTradeOutcomesSettleInAnyOrderTheyArrive(t *testing.T) {
	t.Parallel()
	const confirmed, blocked, failed, retried = "trade.confirmed", "trade.blocked", "trade.failed",
		"trade.retry_requested"
	for name, c := range map[string]struct {
		events      []string
		hasLiveSwap bool
		want        contract.Status
	}{
		"filled":                        {[]string{confirmed, confirmed}, false, contract.Executed},
		"blocked":                       {[]string{blocked, blocked}, false, contract.ExecutionBlocked},
		"retry news before the failure": {[]string{retried, failed}, true, contract.Passed},
		"retry filled":                  {[]string{failed, retried, confirmed}, true, contract.Executed},
		"retry filled before its news":  {[]string{failed, confirmed, retried}, false, contract.Executed},
		"retry failed before its news":  {[]string{failed, failed, retried}, false, contract.ExecutionBlocked},
		"old failure after the fill":    {[]string{confirmed, failed}, false, contract.Executed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, "ana")
			proposal := w.proposed("ana")
			w.liveSwapOf = w.cabal
			if c.hasLiveSwap {
				w.liveSwapOf = proposal
			}
			for _, event := range c.events {
				w.trade(event, proposal)
			}
			w.requireStatus(proposal, c.want)
			w.requireEvents("proposal.created", "proposal.passed")
		})
	}
}

func TestARetryPutsABlockedProposalBackInPlay(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	proposal := w.proposed("ana")
	w.trade("trade.failed", proposal)
	w.requireStatus(proposal, contract.ExecutionBlocked)
	w.liveSwapOf = proposal
	w.trade("trade.retry_requested", proposal)
	w.requireStatus(proposal, contract.Passed)
	w.liveSwapOf = uuid.Nil
	w.trade("trade.failed", proposal)
	w.requireStatus(proposal, contract.ExecutionBlocked)
}

func TestAFillThatLandedBeforeAVoidStillShowsAsExecuted(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "admin")
	proposal := w.proposed("ana")
	w.ok(w.void("admin", proposal, "wrong stock"))
	w.trade("trade.failed", proposal)
	w.requireStatus(proposal, contract.Voided)
	w.trade("trade.confirmed", proposal)
	w.requireStatus(proposal, contract.Executed)
}

func TestACashOutSellIsNotAProposalOutcome(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	w.must(w.deliver("governance.trade_outcome", "trade.confirmed", map[string]any{"parent_id": w.cabal}))
}

func TestTradingMustHoldTheCabalToReadAProposal(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	proposal := w.proposed("ana")
	w.must(w.uow.Do(t.Context(), func(tx *db.Tx) error {
		if _, err := w.module.Proposals.ForExecution(t.Context(), tx, proposal); errs.CodeOf(err) != errs.Internal {
			t.Errorf("read without the lock: %v", err)
		}
		if err := tx.Lock(t.Context(), db.CabalLock, w.cabal); err != nil {
			return err
		}
		got, err := w.module.Proposals.ForExecution(t.Context(), tx, proposal)
		if got.Status != contract.Passed || got.Amount != 100*dollar {
			t.Errorf("read %+v", got)
		}
		return err
	}))
}

func TestTheContractListsOpenProposalsAndWhoHasNotVoted(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana", "ben", "cat")
	closed, open := w.proposed("ana"), w.proposed("ana")
	w.ok(w.withdraw("ana", closed))
	proposals, err := w.module.Proposals.OpenFor(t.Context(), w.uow, w.cabal)
	w.must(err)
	if len(proposals) != 1 || proposals[0].ID != open {
		t.Fatalf("open proposals are %+v", proposals)
	}
	voters, err := w.module.Proposals.UncastVoters(t.Context(), w.uow, open)
	w.must(err)
	if len(voters) != 2 || slices.Contains(voters, w.users["ana"]) {
		t.Fatalf("still to vote: %v", voters)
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
	for route := range governance.New(governance.Deps{}).Routes {
		if !slices.Contains(specified, route) {
			t.Errorf("openapi.yaml misses %s", route)
		}
	}
}

func TestAQuoteOfNothingIsNoRouteAndAnUnpricedPotIsNotJudged(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "ana")
	w.pot.IsPriced = false
	if got := w.propose("ana"); got.Code != "PriceUnavailable" {
		t.Errorf("an unpriced pot replied %d %q", got.HTTPStatus, got.Code)
	}
	w.quoteOut = new(big.Int)
	if got := w.propose("ana"); got.Code != "NoRoute" {
		t.Errorf("a quote of nothing replied %d %q", got.HTTPStatus, got.Code)
	}
}
