package app_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/app"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type fate int

const (
	lands fate = iota
	isRejected
	isDropped
)

type fakeTx struct {
	Signature string         `json:"signature"`
	LastValid int64          `json:"last_valid"`
	Moves     []ledger.Delta `json:"moves"`
}

type fakeChain struct {
	mu          sync.Mutex
	height      int64
	signed      int
	landed      int
	fates       []fate
	seen        map[string]fate
	bodies      map[string]fakeTx
	balances    map[string]ledger.Amount
	isPrivyDown bool
	isRPCDown   bool
}

func newFakeChain() *fakeChain {
	return &fakeChain{
		height: 1, seen: map[string]fate{}, bodies: map[string]fakeTx{}, balances: map[string]ledger.Amount{},
	}
}

func rpcDown() error { return errs.New(errs.Unavailable, "the RPC is down") }

func (c *fakeChain) Sign(_ context.Context, t app.Transfer) (ledger.SignedTx, error) {
	return c.sign(ledger.Delta{Address: t.From.Address, Mint: t.Mint, Amount: t.Amount.Neg()},
		ledger.Delta{Address: t.To, Mint: t.Mint, Amount: t.Amount})
}

func (c *fakeChain) sign(moves ...ledger.Delta) (ledger.SignedTx, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isPrivyDown {
		return ledger.SignedTx{}, errs.NewCode(errs.Unavailable, identity.PrivyUnavailable, "Privy is down")
	}
	c.signed++
	tx := fakeTx{Signature: "sig-" + strconv.Itoa(c.signed), LastValid: c.height + 150, Moves: moves}
	body, err := json.Marshal(tx)
	return ledger.SignedTx{Bytes: body, Signature: tx.Signature, LastValidBlockHeight: tx.LastValid}, err
}

func (c *fakeChain) TokenBalance(_ context.Context, address, mint string) (ledger.Amount, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isRPCDown {
		return ledger.Amount{}, rpcDown()
	}
	return c.balances[address+" "+mint], nil
}

func (*fakeChain) EnsureRent(context.Context, string) error { return nil }

func (c *fakeChain) credit(move ledger.Delta) {
	key := move.Address + " " + move.Mint
	c.balances[key] = c.balances[key].Add(move.Amount)
}

func (c *fakeChain) Broadcast(_ context.Context, signedTx []byte) error {
	var tx fakeTx
	if err := json.Unmarshal(signedTx, &tx); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isRPCDown {
		return rpcDown()
	}
	if _, isSeen := c.seen[tx.Signature]; isSeen || c.height > tx.LastValid {
		return nil
	}
	c.seen[tx.Signature] = lands
	if len(c.fates) > 0 {
		c.seen[tx.Signature], c.fates = c.fates[0], c.fates[1:]
	}
	if c.seen[tx.Signature] == lands {
		c.landed++
		c.bodies[tx.Signature] = tx
		for _, move := range tx.Moves {
			c.credit(move)
		}
	}
	return nil
}

func (c *fakeChain) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isRPCDown {
		return ledger.FinalizedHead{}, rpcDown()
	}
	return ledger.FinalizedHead{BlockHeight: c.height, Slot: c.height}, nil
}

func (c *fakeChain) Status(_ context.Context, signature string, _ int64) (ledger.Sighting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, isSeen := c.seen[signature]
	switch {
	case !isSeen || f == isDropped:
		return ledger.Sighting{State: ledger.SightingMissing}, nil
	case f == isRejected:
		return ledger.Sighting{State: ledger.SightingRejected, Reason: "program error"}, nil
	}
	return ledger.Sighting{
		State: ledger.SightingFinalized, Landing: ledger.Landing{Slot: 1, Deltas: c.bodies[signature].Moves},
	}, nil
}

func (c *fakeChain) advance(blocks int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.height += blocks
}

type wallets struct{ identity.Wallets }

func (wallets) Get(_ context.Context, _ dbQuerier, owner identity.WalletOwner) (identity.Wallet, error) {
	return identity.Wallet{Owner: owner, Address: addressOf(owner.ID)}, nil
}

func addressOf(id uuid.UUID) string { return "address-" + id.String() }
