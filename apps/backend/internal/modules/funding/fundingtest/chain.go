package fundingtest

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"strconv"
	"sync"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Fate int

const (
	Lands Fate = iota
	LandsLate
	IsRejected
	IsDropped
)

const nativeSOL = "SOL"

type fakeTx struct {
	Signature string `json:"signature"`
	LastValid int64  `json:"last_valid"`
	From      string `json:"from"`
	To        string `json:"to"`
	Mint      string `json:"mint"`
	Amount    int64  `json:"amount"`
}

type Chain struct {
	mu          sync.Mutex
	height      int64
	signatures  int
	Signed      int
	Fates       []Fate
	seen        map[string]Fate
	accounts    map[string]app.TokenAccount
	owners      map[string]string
	history     []domain.Transaction
	SOL         map[string]int64
	Released    []uuid.UUID
	IsRPCDown   bool
	IsPrivyDown bool
	IsSendDown  bool
	SignError   error
	OnBalances  func()
}

func NewChain() *Chain {
	return &Chain{
		height: 1, seen: map[string]Fate{}, accounts: map[string]app.TokenAccount{},
		owners: map[string]string{}, SOL: map[string]int64{},
	}
}

func down(what string) error { return errs.New(errs.Unavailable, what+" is down") }

func (c *Chain) nextSignature() string {
	c.signatures++
	return "sig-" + strconv.Itoa(c.signatures)
}

func (c *Chain) Pay(from, to, mint string, amount int64) (signature string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	signature = c.nextSignature()
	c.apply(fakeTx{Signature: signature, From: from, To: to, Mint: mint, Amount: amount})
	return signature
}

func (c *Chain) apply(tx fakeTx) {
	if tx.Mint == nativeSOL {
		c.SOL[tx.To] += tx.Amount
		return
	}
	transaction := domain.Transaction{Signature: tx.Signature, Signers: []string{tx.From}}
	for _, side := range []struct {
		owner  string
		amount int64
	}{{tx.From, -tx.Amount}, {tx.To, tx.Amount}} {
		address := TokenAccount(side.owner, tx.Mint)
		account, isOpen := c.accounts[address]
		if !isOpen {
			account = app.TokenAccount{Address: address, Mint: tx.Mint, Balance: new(big.Int)}
		}
		account.Balance = new(big.Int).Add(account.Balance, big.NewInt(side.amount))
		c.accounts[address], c.owners[address] = account, side.owner
		transaction.Changes = append(transaction.Changes, domain.TokenChange{
			TokenAccount: address, Owner: side.owner, Mint: tx.Mint, Amount: big.NewInt(side.amount),
		})
	}
	c.history = append(c.history, transaction)
}

func TokenAccount(owner, mint string) string { return owner + "/" + mint }

func (c *Chain) Lose(owner, mint string, amount int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	account := c.accounts[TokenAccount(owner, mint)]
	account.Balance = new(big.Int).Sub(account.Balance, big.NewInt(amount))
	c.accounts[account.Address] = account
}

func (c *Chain) Balance(owner, mint string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	account, isOpen := c.accounts[TokenAccount(owner, mint)]
	if !isOpen {
		return 0
	}
	return account.Balance.Int64()
}

func (c *Chain) TokenAccounts(_ context.Context, owner string) ([]app.TokenAccount, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsRPCDown {
		return nil, down("the RPC")
	}
	var accounts []app.TokenAccount
	for address, account := range c.accounts {
		if c.owners[address] == owner {
			accounts = append(accounts, account)
		}
	}
	if c.OnBalances != nil {
		c.OnBalances()
	}
	return accounts, nil
}

func (c *Chain) TransactionsAfter(_ context.Context, account, signature string) ([]domain.Transaction, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsRPCDown {
		return nil, down("the RPC")
	}
	var after []domain.Transaction
	for _, transaction := range c.history {
		for _, change := range transaction.Changes {
			if change.TokenAccount == account {
				after = append(after, transaction)
			}
		}
		if transaction.Signature == signature {
			after = nil
		}
	}
	return after, nil
}

func (c *Chain) Lamports(_ context.Context, address string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsRPCDown {
		return 0, down("the RPC")
	}
	return c.SOL[address], nil
}

func (c *Chain) sign(tx fakeTx) (ledger.SignedTx, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsPrivyDown {
		return ledger.SignedTx{}, down("privy")
	}
	if c.SignError != nil {
		return ledger.SignedTx{}, c.SignError
	}
	c.Signed++
	tx.Signature, tx.LastValid = c.nextSignature(), c.height+150
	body, err := json.Marshal(tx)
	return ledger.SignedTx{
		Bytes: body, Signature: tx.Signature, LastValidBlockHeight: tx.LastValid,
	}, errs.Wrap(err, "encode transaction")
}

func (c *Chain) SignTransfer(_ context.Context, t app.Transfer) (ledger.SignedTx, error) {
	return c.sign(fakeTx{From: t.From.Address, To: t.To, Mint: t.Mint, Amount: t.Amount.Big().Int64()})
}

func (c *Chain) SignTopUp(_ context.Context, address string, lamports int64) (ledger.SignedTx, error) {
	return c.sign(fakeTx{From: "relayer", To: address, Mint: nativeSOL, Amount: lamports})
}

func (c *Chain) ReleaseSponsorship(_ context.Context, _ *db.Tx, chainTxID uuid.UUID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Released = append(c.Released, chainTxID)
	return nil
}

func (c *Chain) Broadcast(_ context.Context, signedTx []byte) error {
	var tx fakeTx
	if err := json.Unmarshal(signedTx, &tx); err != nil {
		return errs.Wrap(err, "decode transaction")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsRPCDown || c.IsSendDown {
		return down("the RPC")
	}
	if _, isSeen := c.seen[tx.Signature]; isSeen || c.height > tx.LastValid {
		return nil
	}
	got := Lands
	if len(c.Fates) > 0 {
		got, c.Fates = c.Fates[0], c.Fates[1:]
	}
	c.seen[tx.Signature] = got
	if got == Lands || got == LandsLate {
		c.apply(tx)
	}
	return nil
}

func (c *Chain) FinalizedHead(context.Context) (ledger.FinalizedHead, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.IsRPCDown {
		return ledger.FinalizedHead{}, down("the RPC")
	}
	return ledger.FinalizedHead{BlockHeight: c.height, Slot: c.height + 1000}, nil
}

func (c *Chain) Status(_ context.Context, signature string, _ int64) (ledger.Sighting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	got, isSeen := c.seen[signature]
	switch {
	case !isSeen || got == IsDropped:
		return ledger.Sighting{State: ledger.SightingMissing}, nil
	case got == IsRejected:
		return ledger.Sighting{State: ledger.SightingRejected, Reason: "custom program error"}, nil
	case got == LandsLate:
		c.seen[signature] = Lands
		return ledger.Sighting{State: ledger.SightingPending}, nil
	}
	return ledger.Sighting{State: ledger.SightingFinalized, Landing: ledger.Landing{Slot: c.height}}, nil
}

func (c *Chain) Advance(blocks int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.height += blocks
}

func Address(n byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	value, digit, text := new(big.Int).SetBytes(bytes.Repeat([]byte{n}, 32)), new(big.Int), ""
	for value.Sign() > 0 {
		value.DivMod(value, big.NewInt(58), digit)
		text = string(alphabet[digit.Int64()]) + text
	}
	return text
}
