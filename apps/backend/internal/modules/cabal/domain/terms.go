package domain

import (
	"math/big"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	minNameLength = 3
	maxNameLength = 40
	minStake      = 10_000
)

type Terms struct {
	Name  string
	Rules contract.Rules
}

type Edit struct {
	Name                  *string
	JoinMode              *contract.JoinMode
	VoterMode             *contract.VoterMode
	Threshold             *contract.VoteThreshold
	ProposalExpirySeconds *int32
	SlippageBps           *int32
	MaxTradeBps           *int32
}

func NewTerms(edit Edit) (Terms, error) {
	return edit.Apply(Terms{Rules: contract.Rules{SlippageBps: 100, MaxTradeBps: 10_000}})
}

func (e Edit) Apply(terms Terms) (Terms, error) {
	replace(&terms.Name, e.Name)
	replace(&terms.Rules.JoinMode, e.JoinMode)
	replace(&terms.Rules.VoterMode, e.VoterMode)
	replace(&terms.Rules.Threshold, e.Threshold)
	replace(&terms.Rules.ProposalExpirySeconds, e.ProposalExpirySeconds)
	replace(&terms.Rules.SlippageBps, e.SlippageBps)
	replace(&terms.Rules.MaxTradeBps, e.MaxTradeBps)
	terms.Name = strings.Join(strings.Fields(terms.Name), " ")
	if !isName(terms.Name) || !isAllowed(terms.Rules) {
		return Terms{}, errs.New(errs.InvalidInput, "the cabal's name or a rule is out of range")
	}
	return terms, nil
}

func IsWorthHolding(micros *big.Int) bool { return micros.Cmp(big.NewInt(minStake)) >= 0 }

func StakeValue(shares, totalShares, potMicros *big.Int) *big.Int {
	if shares == nil || totalShares.Sign() <= 0 {
		return new(big.Int)
	}
	value := new(big.Int).Mul(shares, potMicros)
	return value.Quo(value, totalShares)
}

func replace[T any](into, value *T) {
	if value != nil {
		*into = *value
	}
}

func isName(name string) bool {
	length := utf8.RuneCountInString(name)
	return length >= minNameLength && length <= maxNameLength && !strings.ContainsFunc(name, isHidden) &&
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

func isHidden(r rune) bool {
	return r == utf8.RuneError || !unicode.IsPrint(r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

func isAllowed(r contract.Rules) bool {
	return slices.Contains([]contract.JoinMode{contract.JoinOpen, contract.JoinByRequest}, r.JoinMode) &&
		slices.Contains([]contract.VoterMode{contract.EveryoneVotes, contract.ListedVoters}, r.VoterMode) &&
		slices.Contains([]contract.VoteThreshold{contract.Majority, contract.Unanimous}, r.Threshold) &&
		slices.Contains([]int32{3600, 86_400, 604_800}, r.ProposalExpirySeconds) &&
		r.SlippageBps >= 1 && r.SlippageBps <= 300 && r.MaxTradeBps >= 100 && r.MaxTradeBps <= 10_000
}
