package authtest

import (
	"context"
	"strconv"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Privy struct {
	mu      sync.Mutex
	isDown  bool
	asked   int
	methods map[string][]auth.LoginMethod
	wallets map[string]auth.Wallet
}

func NewPrivy() *Privy {
	return &Privy{methods: map[string][]auth.LoginMethod{}, wallets: map[string]auth.Wallet{}}
}

func (p *Privy) SignUp(name string, methods ...auth.LoginMethod) (token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.methods[name] = methods
	return name
}

func (p *Privy) GoDown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isDown = true
}

func (p *Privy) WalletCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.wallets)
}

func (p *Privy) WalletRequests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.asked
}

func (p *Privy) VerifyToken(_ context.Context, token string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, isKnown := p.methods[token]; !isKnown {
		return "", errs.New(errs.Unauthorized, "unknown token")
	}
	return token, nil
}

func (p *Privy) LoginMethods(_ context.Context, privyUserID string) ([]auth.LoginMethod, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isDown {
		return nil, errs.New(errs.Unavailable, "privy is down")
	}
	return p.methods[privyUserID], nil
}

func (p *Privy) FindOrCreateWallet(_ context.Context, privyUserID string) (auth.Wallet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isDown {
		return auth.Wallet{}, errs.New(errs.Unavailable, "privy is down")
	}
	p.asked++
	if wallet, isFound := p.wallets[privyUserID]; isFound {
		return wallet, nil
	}
	n := strconv.Itoa(len(p.wallets) + 1)
	p.wallets[privyUserID] = auth.Wallet{ID: "wallet-" + n, Address: "address-" + n}
	return p.wallets[privyUserID], nil
}
