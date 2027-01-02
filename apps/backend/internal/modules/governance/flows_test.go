package governance_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestFlow09ProposeTradeEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "09", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.propose("ana")
		},
		"InvalidInput": func(w *world) reply {
			return w.proposeWith("ana", w.order("hold", dollar), w.newKey())
		},
		"Unauthorized": func(w *world) reply {
			w.ban("ana")
			return w.propose("ana")
		},
		"NotCabalMember": func(w *world) reply {
			return w.propose("admin")
		},
		"AssetNotFound": func(w *world) reply {
			order := w.order("buy", dollar)
			w.asset = uuid.Nil
			return w.proposeWith("ana", order, w.newKey())
		},
		"AssetUntradable": func(w *world) reply {
			w.tradability = market.Untradable
			return w.propose("ana")
		},
		"AssetPaused": func(w *world) reply {
			w.tradability = market.Paused
			return w.propose("ana")
		},
		"NoRoute": func(w *world) reply {
			w.quoteErr = errs.NewCode(errs.Conflict, "NoRoute", "no route")
			return w.propose("ana")
		},
		"JupiterUnavailable": func(w *world) reply {
			w.quoteErr = errs.NewCode(errs.Unavailable, market.JupiterUnavailable, "jupiter is down")
			return w.propose("ana")
		},
		"PriceUnavailable": func(w *world) reply {
			w.now = w.now.Add(6 * time.Minute)
			return w.propose("ana")
		},
		"PotExceeded": func(w *world) reply {
			return w.proposeWith("ana", w.order("buy", w.pot.CashMicros+1), w.newKey())
		},
		"CabalSharesShort": func(w *world) reply {
			return w.proposeWith("ana", w.order("sell", w.pot.Units[w.asset]+1), w.newKey())
		},
		"OverTradeCap": func(w *world) reply {
			return w.proposeWith("ana", w.order("buy", 500*dollar+1), w.newKey())
		},
	})
}

func TestFlow10VoteAndCloseEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "10", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.vote("ben", w.proposed("ana"), "yes")
		},
		"Unauthorized": func(w *world) reply {
			proposal := w.proposed("ana")
			w.ban("ben")
			return w.vote("ben", proposal, "yes")
		},
		"ProposalNotFound": func(w *world) reply {
			return w.vote("ben", w.cabal, "yes")
		},
		"NotCabalMember": func(w *world) reply {
			proposal := w.proposed("ana")
			w.outsiders = append(w.outsiders, w.users["ben"])
			return w.vote("ben", proposal, "yes")
		},
		"NotAVoter": func(w *world) reply {
			w.nonVoters = append(w.nonVoters, w.users["cat"])
			return w.vote("cat", w.proposed("ana"), "yes")
		},
		"ProposalClosed": func(w *world) reply {
			proposal := w.proposed("ana")
			w.ok(w.vote("ben", proposal, "yes"))
			return w.vote("cat", proposal, "no")
		},
	})
}

func TestFlow13WithdrawProposalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "13", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.withdraw("ana", w.proposed("ana"))
		},
		"Unauthorized": func(w *world) reply {
			return w.withdraw("expired", w.proposed("ana"))
		},
		"ProposalNotFound": func(w *world) reply {
			return w.withdraw("ana", w.cabal)
		},
		"NotProposer": func(w *world) reply {
			return w.withdraw("ben", w.proposed("ana"))
		},
		"ProposalClosed": func(w *world) reply {
			proposal := w.proposed("ana")
			w.pastExpiry(proposal)
			return w.withdraw("ana", proposal)
		},
		"WithdrawNotAllowed": func(w *world) reply {
			proposal := w.proposed("ana")
			w.ok(w.vote("ben", proposal, "no"))
			return w.withdraw("ana", proposal)
		},
	})
}

func TestFlow13aVoidProposalEndsInEveryListedOutcome(t *testing.T) {
	t.Parallel()
	testOutcomes(t, "13a", map[string]func(w *world) reply{
		"ok": func(w *world) reply {
			return w.void("admin", w.proposed("ana"), "wrong stock")
		},
		"ReasonRequired": func(w *world) reply {
			return w.void("admin", w.proposed("ana"), "  ")
		},
		"AdminForbidden": func(w *world) reply {
			return w.void("ana", w.proposed("ana"), "wrong stock")
		},
		"ProposalNotFound": func(w *world) reply {
			return w.void("admin", w.cabal, "wrong stock")
		},
		"ProposalClosed": func(w *world) reply {
			proposal := w.proposed("ana")
			w.ok(w.withdraw("ana", proposal))
			return w.void("admin", proposal, "wrong stock")
		},
		"LiveSwapExists": func(w *world) reply {
			proposal := w.proposed("ana")
			w.ok(w.vote("ben", proposal, "yes"))
			w.liveSwapOf = proposal
			return w.void("admin", proposal, "wrong stock")
		},
	})
}
