package app

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

const (
	priceIsFreshFor    = 150 * time.Second
	priceIsGivenUpFrom = 15 * time.Minute
)

type pot struct {
	usdc            string
	now             time.Time
	treasury, venue map[string]ledger.Amount
	shares          ledger.Amount
	prices          map[string]Price
}

func (a App) pot(ctx context.Context, q db.Querier, cabalID uuid.UUID, alsoPrice ...string) (pot, error) {
	balances, err := a.Reader.Balances(ctx, q, ledger.Cabal(cabalID))
	if err != nil {
		return pot{}, err
	}
	p := pot{usdc: a.USDC, now: a.Now(), treasury: map[string]ledger.Amount{}, venue: map[string]ledger.Amount{}}
	for _, balance := range balances {
		if balance.Account == ledger.Treasury {
			p.treasury[balance.Asset] = balance.Amount
		}
		if balance.Account == ledger.Venue {
			p.venue[balance.Asset] = balance.Amount
		}
		if balance.Account == ledger.Issued {
			p.shares = balance.Amount.Neg()
		}
	}
	mints := slices.Concat(p.stocks(), alsoPrice)
	if len(mints) > 0 {
		p.prices, err = a.Prices.Latest(ctx, q, mints)
	}
	return p, err
}

func (p pot) stocks() []string {
	held := maps.Clone(p.treasury)
	maps.Copy(held, p.venue)
	delete(held, p.usdc)
	return slices.Sorted(maps.Keys(held))
}

func (p pot) isFresh(mint string) bool {
	price, isFound := p.prices[mint]
	return isFound && p.now.Sub(price.At) <= priceIsFreshFor
}

func (p pot) isGivenUp(mint string) bool {
	return p.now.Sub(p.prices[mint].At) >= priceIsGivenUpFrom
}

func (p pot) isPriced() bool {
	return !slices.ContainsFunc(p.stocks(), func(mint string) bool { return !p.isFresh(mint) })
}

func (p pot) value() (ledger.Amount, error) {
	total := p.treasury[p.usdc].Add(p.venue[p.usdc])
	for _, mint := range p.stocks() {
		price := p.prices[mint]
		worth, err := ledger.MulDivCeil(p.treasury[mint].Add(p.venue[mint]), price.Micros, price.PerUnits)
		if err != nil {
			return ledger.Amount{}, err
		}
		total = total.Add(worth)
	}
	return total, nil
}

func (a App) LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error {
	return a.Store.LockCabal(ctx, tx, cabalID)
}

func (a App) Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (contract.PotSnapshot, error) {
	p, err := a.pot(ctx, tx, cabalID)
	if err != nil {
		return contract.PotSnapshot{}, err
	}
	snapshot := contract.PotSnapshot{
		Treasury: bigs(p.treasury), Venue: bigs(p.venue), TotalShares: p.shares.Big(), Value: new(big.Int),
		PricedAt: p.now, IsPriced: p.isPriced(),
	}
	for _, mint := range p.stocks() {
		if at := p.prices[mint].At; at.Before(snapshot.PricedAt) {
			snapshot.PricedAt = at
		}
	}
	if !snapshot.IsPriced {
		return snapshot, nil
	}
	value, err := p.value()
	snapshot.Value = value.Big()
	return snapshot, err
}

func bigs(amounts map[string]ledger.Amount) map[string]*big.Int {
	out := make(map[string]*big.Int, len(amounts))
	for asset, amount := range amounts {
		out[asset] = amount.Big()
	}
	return out
}
