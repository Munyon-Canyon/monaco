package domain

import "math/big"

type TokenChange struct {
	TokenAccount string
	Owner        string
	Mint         string
	Amount       *big.Int
}

type Transaction struct {
	Signature string
	Changes   []TokenChange
}

func (t Transaction) InflowTo(tokenAccount string) (TokenChange, bool) {
	for _, change := range t.Changes {
		if change.TokenAccount == tokenAccount && change.Amount.Sign() > 0 {
			return change, true
		}
	}
	return TokenChange{}, false
}

func (t Transaction) SenderOf(inflow TokenChange) string {
	sent := map[string]*big.Int{}
	sender := ""
	for _, change := range t.Changes {
		if change.Mint != inflow.Mint || change.Owner == inflow.Owner || change.Owner == "" {
			continue
		}
		if sent[change.Owner] == nil {
			sent[change.Owner] = new(big.Int)
		}
		sent[change.Owner].Sub(sent[change.Owner], change.Amount)
	}
	for owner, amount := range sent {
		if amount.Sign() <= 0 {
			continue
		}
		if sender == "" || amount.Cmp(sent[sender]) > 0 || (amount.Cmp(sent[sender]) == 0 && owner < sender) {
			sender = owner
		}
	}
	return sender
}
