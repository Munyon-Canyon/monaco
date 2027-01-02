package app_test

import (
	"context"
	"encoding/json"
	"math/big"
	"strconv"
	"sync"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/jupiter"
)

const potAddress = "pot-address"

type signedSwap struct {
	Signature string          `json:"signature"`
	LastValid int64           `json:"last_valid"`
	Swap      json.RawMessage `json:"swap"`
}

type chain struct {
	mu        sync.Mutex
	jupiter   jupiter.SwapAPI
	height    int64
	signed    int
	isDown    bool
	isDropped bool
	stray     bool
	rejection string
	distort   func(spent, received *big.Int) []ledger.Delta
	received  func(quoted *big.Int) *big.Int
	sightings map[string]ledger.Sighting
	balances  map[string]ledger.Amount
}

func newChain(api jupiter.SwapAPI) *chain {
	return &chain{
		jupiter: api, height: 1, sightings: map[string]ledger.Sighting{}, balances: map[string]ledger.Amount{},
	}
}

func (c *chain) set(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
}

func (*chain) EnsureRent(context.Context, string) error { return nil }

func (c *chain) SignSwap(_ context.Context, _ identity.Wallet, unsigned []byte) (ledger.SignedTx, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.signed++
	tx := signedSwap{Signature: "sig-" + strconv.Itoa(c.signed), LastValid: c.height + 150, Swap: unsigned}
	body, err := json.Marshal(tx)
	return ledger.SignedTx{Bytes: body, Signature: tx.Signature, LastValidBlockHeight: tx.LastValid}, err
}

func (c *chain) Broadcast(_ context.Context, signed []byte) error {
	var tx signedSwap
	if err := json.Unmarshal(signed, &tx); err != nil {
		return err
	}
	terms, err := c.jupiter.DecodeSwap(tx.Swap)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isDown {
		return errs.New(errs.Unavailable, "the RPC is down")
	}
	if _, isSeen := c.sightings[tx.Signature]; isSeen || c.isDropped || c.height > tx.LastValid {
		return nil
	}
	received := new(big.Int).Set(terms.MinOutput)
	if c.received != nil {
		received = c.received(received)
	}
	reason := c.rejection
	if received.Cmp(terms.MinOutput) < 0 {
		reason = "custom program error: " + jupiter.SlippageExceeded
	}
	if reason != "" {
		c.sightings[tx.Signature] = ledger.Sighting{State: ledger.SightingRejected, Reason: reason}
		return nil
	}
	deltas := []ledger.Delta{
		delta(terms.InputMint, new(big.Int).Neg(terms.InputAmount)), delta(terms.OutputMint, received),
	}
	if c.distort != nil {
		deltas = c.distort(terms.InputAmount, received)
	}
	if c.stray {
		deltas = append(deltas, delta(gold, big.NewInt(5)))
	}
	for _, d := range deltas {
		c.balances[d.Mint] = c.balances[d.Mint].Add(d.Amount)
	}
	pool := ledger.Delta{Address: "pool", Mint: terms.InputMint, Amount: ledger.AmountFromBig(terms.InputAmount)}
	c.sightings[tx.Signature] = ledger.Sighting{
		State: ledger.SightingFinalized, Landing: ledger.Landing{Slot: c.height, Deltas: append(deltas, pool)},
	}
	return nil
}

func delta(mint string, amount *big.Int) ledger.Delta {
	return ledger.Delta{Address: potAddress, Mint: mint, Amount: ledger.AmountFromBig(amount)}
}

func (c *chain) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isDown {
		return ledger.FinalizedHead{}, errs.New(errs.Unavailable, "the RPC is down")
	}
	return ledger.FinalizedHead{BlockHeight: c.height, Slot: c.height}, nil
}

func (c *chain) Status(_ context.Context, signature string, _ int64) (ledger.Sighting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sighting, isSeen := c.sightings[signature]; isSeen {
		return sighting, nil
	}
	return ledger.Sighting{State: ledger.SightingMissing}, nil
}

func (c *chain) sentCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sightings)
}

func (c *chain) signedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.signed
}
