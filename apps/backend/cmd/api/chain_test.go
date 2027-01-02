package main

import (
	"context"
	"encoding/json"
	"math/big"
	"slices"
	"strconv"
	"sync"

	"github.com/google/uuid"

	funding "github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	deposits "github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

const poolAddress = "pool"

type transaction struct {
	Signature string         `json:"signature"`
	Moves     []ledger.Delta `json:"moves"`
	Lamports  int64          `json:"lamports"`
}

type chain struct {
	mu       sync.Mutex
	jupiter  jupiter.SwapAPI
	signed   int
	landed   []transaction
	lamports map[string]int64
}

func (c *chain) sign(tx transaction) (ledger.SignedTx, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.signed++
	tx.Signature = "sig-" + strconv.Itoa(c.signed)
	body, err := json.Marshal(tx)
	return ledger.SignedTx{Bytes: body, Signature: tx.Signature, LastValidBlockHeight: 150}, err
}

func pay(from, to, mint string, amount ledger.Amount) []ledger.Delta {
	return []ledger.Delta{{Address: from, Mint: mint, Amount: amount.Neg()}, {Address: to, Mint: mint, Amount: amount}}
}

func (c *chain) SignTransfer(_ context.Context, t funding.Transfer) (ledger.SignedTx, error) {
	return c.sign(transaction{Moves: pay(t.From.Address, t.To, t.Mint, t.Amount)})
}

func (c *chain) Sign(_ context.Context, t treasury.Transfer) (ledger.SignedTx, error) {
	return c.sign(transaction{Moves: pay(t.From.Address, t.To, t.Mint, t.Amount)})
}

func (c *chain) SignTopUp(_ context.Context, address string, lamports int64) (ledger.SignedTx, error) {
	return c.sign(transaction{Moves: []ledger.Delta{{Address: address}}, Lamports: lamports})
}

func (c *chain) SignSwap(_ context.Context, _ identity.Wallet, unsigned []byte) (ledger.SignedTx, error) {
	terms, err := c.jupiter.DecodeSwap(unsigned)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	return c.sign(transaction{Moves: slices.Concat(
		pay(terms.Owner, poolAddress, terms.InputMint, ledger.AmountFromBig(terms.InputAmount)),
		pay(poolAddress, terms.OutputOwner, terms.OutputMint, ledger.AmountFromBig(terms.MinOutput)),
	)})
}

func (*chain) ReleaseSponsorship(context.Context, *db.Tx, uuid.UUID) error { return nil }

func (c *chain) Broadcast(_ context.Context, signed []byte) error {
	var tx transaction
	if err := json.Unmarshal(signed, &tx); err != nil {
		return errs.Wrap(err, "decode transaction")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.find(tx.Signature) != nil {
		return nil
	}
	if tx.Lamports > 0 {
		c.lamports[tx.Moves[0].Address] += tx.Lamports
		tx.Moves = nil
	}
	c.landed = append(c.landed, tx)
	return nil
}

func (c *chain) find(signature string) *transaction {
	for i := range c.landed {
		if c.landed[i].Signature == signature {
			return &c.landed[i]
		}
	}
	return nil
}

func (*chain) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	return ledger.FinalizedHead{BlockHeight: 1, Slot: 1}, nil
}

func (c *chain) Status(_ context.Context, signature string, _ int64) (ledger.Sighting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tx := c.find(signature)
	if tx == nil {
		return ledger.Sighting{State: ledger.SightingMissing}, nil
	}
	return ledger.Sighting{State: ledger.SightingFinalized, Landing: ledger.Landing{Slot: 1, Deltas: tx.Moves}}, nil
}

func (c *chain) TokenBalance(_ context.Context, address, mint string) (ledger.Amount, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.balances(address)[mint], nil
}

func (c *chain) balances(address string) map[string]ledger.Amount {
	held := map[string]ledger.Amount{}
	for _, tx := range c.landed {
		for _, move := range tx.Moves {
			if move.Address == address {
				held[move.Mint] = held[move.Mint].Add(move.Amount)
			}
		}
	}
	return held
}

func (c *chain) TokenAccounts(_ context.Context, owner string) ([]funding.TokenAccount, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	balances := c.balances(owner)
	accounts := make([]funding.TokenAccount, 0, len(balances))
	for mint, held := range balances {
		accounts = append(accounts, funding.TokenAccount{Address: owner + "/" + mint, Mint: mint, Balance: held.Big()})
	}
	return accounts, nil
}

func (c *chain) TransactionsAfter(_ context.Context, account, signature string) ([]deposits.Transaction, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var after []deposits.Transaction
	for _, tx := range c.landed {
		seen := deposits.Transaction{Signature: tx.Signature}
		isTouched := false
		for _, move := range tx.Moves {
			change := deposits.TokenChange{
				TokenAccount: move.Address + "/" + move.Mint, Owner: move.Address, Mint: move.Mint,
				Amount: new(big.Int).Set(move.Amount.Big()),
			}
			if change.Amount.Sign() < 0 {
				seen.Signers = append(seen.Signers, move.Address)
			}
			seen.Changes = append(seen.Changes, change)
			isTouched = isTouched || change.TokenAccount == account
		}
		if isTouched {
			after = append(after, seen)
		}
		if tx.Signature == signature {
			after = nil
		}
	}
	return after, nil
}

func (c *chain) Lamports(_ context.Context, address string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lamports[address], nil
}
