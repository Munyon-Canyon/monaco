package app

import (
	"context"
	"math/big"
	"strings"

	"github.com/google/uuid"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/treasury/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Balances struct {
	Locks  ledger.Locks
	Reader ledger.BalanceReader
	USDC   string
}

func (b Balances) LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	return b.Locks.LockUser(ctx, tx, userID)
}

func (b Balances) Holding(ctx context.Context, tx *db.Tx, userID uuid.UUID) (contract.Holding, error) {
	balances, err := b.Reader.Balances(ctx, tx, ledger.User(userID))
	if err != nil {
		return contract.Holding{}, err
	}
	var cash ledger.Amount
	shares := map[uuid.UUID]*big.Int{}
	for _, balance := range balances {
		if balance.Asset == b.USDC && (balance.Account == ledger.Wallet || balance.Account == ledger.HeldCash) {
			cash = cash.Add(balance.Amount)
		}
		if balance.Account == ledger.Shares {
			cabalID, err := uuid.Parse(strings.TrimPrefix(balance.Asset, "shares:"))
			if err != nil {
				return contract.Holding{}, errs.Wrap(err, "read the cabal of a share balance")
			}
			shares[cabalID] = balance.Amount.Big()
		}
	}
	live, err := store.New(tx).CountLiveOps(ctx, userID)
	if err != nil {
		return contract.Holding{}, errs.Wrap(err, "look for live ops")
	}
	return contract.Holding{
		Cash:             cash.Big(),
		Shares:           shares,
		IsMoneyMoving:    live.Total > 0,
		IsPotMoneyMoving: live.WithAPot > 0,
	}, nil
}
