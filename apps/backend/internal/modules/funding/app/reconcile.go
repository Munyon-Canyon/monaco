package app

import (
	"context"
	"errors"
	"log/slog"
	"math/big"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) ReconcileTreasury(ctx context.Context) error {
	return errors.Join(
		a.eachOp(ctx, ledger.OpBounce, []ledger.OpStatus{ledger.Detected}, a.sendBounce),
		a.eachOp(ctx, ledger.OpBounce, []ledger.OpStatus{ledger.Failed}, a.retryBounce),
		a.eachWallet(ctx, identity.CabalOwner, a.reconcilePot),
	)
}

func (a App) reconcilePot(ctx context.Context, wallet identity.Wallet) error {
	if err := a.DetectExternalDeposit(ctx, wallet); err != nil {
		return err
	}
	cabalID := wallet.Owner.ID
	seqBefore, err := a.Reader.CabalSeq(ctx, a.UoW, cabalID)
	if err != nil {
		return err
	}
	onChain, err := a.holdings(ctx, wallet.Address)
	if err != nil {
		return err
	}
	wasShort := a.Memory.wasShort(cabalID)
	isShort, isConclusive := false, false
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Ledger.LockCabal(ctx, tx, cabalID); err != nil {
			return err
		}
		isConclusive, err = a.isStill(ctx, tx, wallet, seqBefore)
		if err != nil || !isConclusive {
			return err
		}
		isShort, err = a.isPotShort(ctx, tx, wallet, onChain)
		switch {
		case err != nil:
			return err
		case !isShort:
			_, err = a.Pauses.ClearPause(ctx, tx, cabalID, cabal.PausedByReconcileDeficit)
		case wasShort:
			_, err = a.Pauses.Pause(ctx, tx, cabalID, cabal.PausedByReconcileDeficit)
		}
		return err
	})
	if err != nil || !isConclusive {
		return err
	}
	a.Memory.setShort(cabalID, isShort)
	if isShort && wasShort {
		a.Log.ErrorContext(ctx, "the pot holds less on chain than in the book, the cabal is paused",
			slog.String("cabal_id", cabalID.String()))
	}
	return nil
}

func (a App) holdings(ctx context.Context, address string) (map[string]*big.Int, error) {
	accounts, err := a.Chain.TokenAccounts(ctx, address)
	if err != nil {
		return nil, rpcError(err, "read pot balances")
	}
	held := map[string]*big.Int{}
	for _, account := range accounts {
		if held[account.Mint] == nil {
			held[account.Mint] = new(big.Int)
		}
		held[account.Mint].Add(held[account.Mint], account.Balance)
	}
	return held, nil
}

func (a App) isStill(ctx context.Context, tx *db.Tx, wallet identity.Wallet, seqBefore int64) (bool, error) {
	seq, err := a.Reader.CabalSeq(ctx, tx, wallet.Owner.ID)
	if err != nil || seq != seqBefore {
		return false, err
	}
	isMoving, err := store.New(tx).HasCabalTransferInFlight(ctx, wallet.Owner.ID)
	return !isMoving, errs.Wrap(err, "look for a transfer in flight")
}

func (a App) isPotShort(
	ctx context.Context, tx *db.Tx, wallet identity.Wallet, onChain map[string]*big.Int,
) (bool, error) {
	balances, err := a.Reader.Balances(ctx, tx, ledger.Cabal(wallet.Owner.ID))
	if err != nil {
		return false, err
	}
	for mint, units := range missingUnits(balances, onChain) {
		listing, _, err := a.listing(ctx, tx, mint)
		if err != nil {
			return false, err
		}
		if units.Sign() > 0 && !listing.IsDust(units) {
			return true, nil
		}
	}
	return false, nil
}

func missingUnits(balances []ledger.Balance, onChain map[string]*big.Int) map[string]*big.Int {
	missing := map[string]*big.Int{}
	for _, balance := range balances {
		if balance.Account == ledger.External || balance.Account == ledger.Issued {
			continue
		}
		if missing[balance.Asset] == nil {
			missing[balance.Asset] = new(big.Int)
			if held := onChain[balance.Asset]; held != nil {
				missing[balance.Asset].Neg(held)
			}
		}
		missing[balance.Asset].Add(missing[balance.Asset], balance.Amount.Big())
	}
	return missing
}
