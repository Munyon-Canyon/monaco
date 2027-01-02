package app

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type quote struct {
	asset market.Asset
	price market.Price
}

func (q quote) worth(
	units ledger.Amount, divide func(a, b, divisor ledger.Amount) (ledger.Amount, error),
) (ledger.Amount, error) {
	sharesPerToken := q.asset.SharesPerToken(q.price.At)
	microsPerToken := new(big.Int).Mul(q.price.MicrosPerShare, big.NewInt(sharesPerToken.Num))
	unitsPerToken := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(q.asset.Decimals)), nil)
	return divide(units, ledger.AmountFromBig(microsPerToken),
		ledger.AmountFromBig(unitsPerToken.Mul(unitsPerToken, big.NewInt(sharesPerToken.Den))))
}

func (a App) quotes(ctx context.Context, q db.Querier, mints []string) (map[string]quote, error) {
	assets, err := a.Catalog.ByMint(ctx, q, mints)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(assets))
	for _, asset := range assets {
		ids = append(ids, asset.ID)
	}
	prices, err := a.Prices.Latest(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	quotes := map[string]quote{}
	for _, asset := range assets {
		if price, isPriced := prices[asset.ID]; isPriced {
			quotes[asset.Mint] = quote{asset: asset, price: price}
		}
	}
	return quotes, nil
}

const (
	priceIsFreshFor    = 150 * time.Second
	priceIsGivenUpFrom = 15 * time.Minute
)

type pot struct {
	usdc            string
	now             time.Time
	treasury, venue map[string]ledger.Amount
	shares          ledger.Amount
	prices          map[string]quote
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
		p.prices, err = a.quotes(ctx, q, mints)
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
	q, isFound := p.prices[mint]
	return isFound && p.now.Sub(q.price.At) <= priceIsFreshFor &&
		q.asset.SharesPerToken(q.price.At) == q.asset.SharesPerToken(p.now)
}

func (p pot) isGivenUp(mint string) bool {
	return p.now.Sub(p.prices[mint].price.At) >= priceIsGivenUpFrom
}

func (p pot) isPriced() bool {
	return !slices.ContainsFunc(p.stocks(), func(mint string) bool { return !p.isFresh(mint) })
}

func (p pot) value() (ledger.Amount, error) {
	total := p.treasury[p.usdc].Add(p.venue[p.usdc])
	for _, mint := range p.stocks() {
		worth, err := p.prices[mint].worth(p.treasury[mint].Add(p.venue[mint]), ledger.MulDivCeil)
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
		if at := p.prices[mint].price.At; at.Before(snapshot.PricedAt) {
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
