package app

import (
	"context"
	"maps"
	"slices"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type inflow struct {
	domain.TokenChange
	signature string
	sender    string
}

type recorder func(ctx context.Context, tx *db.Tx, wallet identity.Wallet, in inflow) error

func (a App) scan(ctx context.Context, wallet identity.Wallet, record recorder) error {
	accounts, err := a.Chain.TokenAccounts(ctx, wallet.Address)
	if err != nil {
		return rpcError(err, "list token accounts")
	}
	addresses := slices.Collect(maps.Keys(wallet.Cursors))
	for _, account := range accounts {
		if wallet.Owner.Kind == identity.CabalOwner || account.Mint == a.USDC {
			addresses = append(addresses, account.Address)
		}
	}
	slices.Sort(addresses)
	for _, address := range slices.Compact(addresses) {
		if err := a.scanTokenAccount(ctx, wallet, address, record); err != nil {
			return err
		}
	}
	return nil
}

func (a App) scanTokenAccount(
	ctx context.Context, wallet identity.Wallet, tokenAccount string, record recorder,
) error {
	cursor := wallet.Cursors[tokenAccount]
	transactions, err := a.Chain.TransactionsAfter(ctx, tokenAccount, cursor)
	if err != nil {
		return rpcError(err, "read token account history")
	}
	for _, transaction := range transactions {
		isMoved := false
		err := a.UoW.Do(ctx, func(tx *db.Tx) error {
			if err := a.lockOwner(ctx, tx, wallet.Owner); err != nil {
				return err
			}
			if err := a.recordUnbooked(ctx, tx, wallet, tokenAccount, transaction, record); err != nil {
				return err
			}
			isMoved, err = a.Wallets.AdvanceCursor(ctx, tx, identity.CursorMove{
				WalletID: wallet.ID, TokenAccount: tokenAccount, From: cursor, To: transaction.Signature,
			})
			return err
		})
		if err != nil || !isMoved {
			return err
		}
		cursor = transaction.Signature
	}
	return nil
}

func (a App) recordUnbooked(
	ctx context.Context, tx *db.Tx, wallet identity.Wallet, tokenAccount string,
	transaction domain.Transaction, record recorder,
) error {
	change, isInflow := transaction.InflowTo(tokenAccount)
	if !isInflow {
		return nil
	}
	isBooked, err := a.isBookedBySender(ctx, tx, wallet.Owner, transaction.Signature)
	if err != nil || isBooked {
		return err
	}
	return record(ctx, tx, wallet, inflow{
		TokenChange: change, signature: transaction.Signature, sender: transaction.SenderOf(change),
	})
}

func (a App) isBookedBySender(
	ctx context.Context, tx *db.Tx, owner identity.WalletOwner, signature string,
) (bool, error) {
	sent, isOurs, err := a.Reader.ChainTxBySignature(ctx, tx, signature)
	if err != nil || !isOurs || sent.Kind == ledger.ChainTopUp {
		return false, err
	}
	op, err := a.Reader.Op(ctx, tx, sent.OpID)
	if err != nil {
		return false, err
	}
	if owner.Kind == identity.UserOwner {
		return op.UserID == owner.ID && (sent.Kind == ledger.ChainPayout || sent.Kind == ledger.ChainRefund), nil
	}
	return op.CabalID == owner.ID && (sent.Kind == ledger.ChainFund || sent.Kind == ledger.ChainSwap), nil
}

func (a App) lockOwner(ctx context.Context, tx *db.Tx, owner identity.WalletOwner) error {
	if owner.Kind == identity.CabalOwner {
		return a.Ledger.LockCabal(ctx, tx, owner.ID)
	}
	return a.Ledger.LockUser(ctx, tx, owner.ID)
}
