package app_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

type fate int

const (
	lands fate = iota
	landsLate
	isRejected
	isDropped
)

type fakeTx struct {
	Signature string           `json:"signature"`
	LastValid int64            `json:"last_valid"`
	Moves     []contract.Delta `json:"moves"`
}

type fakeChain struct {
	mu        sync.Mutex
	height    int64
	signed    int
	fates     []fate
	seen      map[string]fate
	landed    map[string]contract.Landing
	balances  map[string]contract.Amount
	minSlots  []int64
	outage    error
	rejection string
}

func newFakeChain() *fakeChain {
	return &fakeChain{
		height: 1, seen: map[string]fate{}, landed: map[string]contract.Landing{},
		balances: map[string]contract.Amount{},
	}
}

func (c *fakeChain) sign(moves ...contract.Delta) (contract.SignedTx, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.signed++
	tx := fakeTx{Signature: "sig-" + strconv.Itoa(c.signed), LastValid: c.height + 150, Moves: moves}
	body, err := json.Marshal(tx)
	return contract.SignedTx{Bytes: body, Signature: tx.Signature, LastValidBlockHeight: tx.LastValid}, err
}

func (c *fakeChain) Broadcast(_ context.Context, signedTx []byte) error {
	var tx fakeTx
	if err := json.Unmarshal(signedTx, &tx); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.outage != nil {
		return c.outage
	}
	if _, isSeen := c.seen[tx.Signature]; isSeen || c.height > tx.LastValid {
		return nil
	}
	c.seen[tx.Signature] = lands
	if len(c.fates) > 0 {
		c.seen[tx.Signature], c.fates = c.fates[0], c.fates[1:]
	}
	if f := c.seen[tx.Signature]; f == lands || f == landsLate {
		c.landed[tx.Signature] = contract.Landing{Slot: c.height, Deltas: tx.Moves}
		for _, move := range tx.Moves {
			c.credit(move)
		}
	}
	return nil
}

func (c *fakeChain) credit(move contract.Delta) {
	key := move.Address + " " + move.Mint
	c.balances[key] = c.balances[key].Add(move.Amount)
}

func (c *fakeChain) FinalizedHead(context.Context) (contract.FinalizedHead, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return contract.FinalizedHead{BlockHeight: c.height, Slot: c.height + 1000}, nil
}

func (c *fakeChain) Status(_ context.Context, signature string, minSlot int64) (contract.Sighting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.outage != nil {
		return contract.Sighting{}, c.outage
	}
	c.minSlots = append(c.minSlots, minSlot)
	f, isSeen := c.seen[signature]
	switch {
	case !isSeen || f == isDropped:
		return contract.Sighting{State: contract.SightingMissing}, nil
	case f == isRejected:
		return contract.Sighting{State: contract.SightingRejected, Reason: c.rejection}, nil
	case f == landsLate:
		c.seen[signature] = lands
		return contract.Sighting{State: contract.SightingPending}, nil
	}
	return contract.Sighting{State: contract.SightingFinalized, Landing: c.landed[signature]}, nil
}

func (c *fakeChain) advance(blocks int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.height += blocks
}

func (c *fakeChain) balance(address, mint string) contract.Amount {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.balances[address+" "+mint]
}

func (c *fakeChain) landedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.landed)
}
