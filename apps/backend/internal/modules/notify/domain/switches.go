package domain

import (
	"slices"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Kind string

const (
	ProposalOpened Kind = "proposal_opened"
	VoteClosing    Kind = "vote_closing"
	TradeDone      Kind = "trade_done"
	Money          Kind = "money"
	Replies        Kind = "replies"
)

func Kinds() []Kind { return []Kind{ProposalOpened, VoteClosing, TradeDone, Money, Replies} }

func ParseKind(raw string) (Kind, error) {
	if !slices.Contains(Kinds(), Kind(raw)) {
		return "", errs.New(errs.InvalidInput, "unknown push kind")
	}
	return Kind(raw), nil
}

type Switches map[Kind]bool

func ParseSwitches(raw map[string]*bool) (Switches, error) {
	switches := make(Switches, len(raw))
	for name, isOn := range raw {
		kind, err := ParseKind(name)
		if err != nil {
			return nil, err
		}
		if isOn == nil {
			return nil, errs.New(errs.InvalidInput, "a push switch is on or off")
		}
		switches[kind] = *isOn
	}
	if len(switches) != len(Kinds()) {
		return nil, errs.New(errs.InvalidInput, "every push kind needs its switch")
	}
	return switches, nil
}
