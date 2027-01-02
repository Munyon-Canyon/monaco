package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) ReceiveBalanceWebhook(ctx context.Context, addresses []string) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		reported := map[uuid.UUID]bool{}
		for _, address := range addresses {
			wallet, isKnown, err := a.Wallets.ByAddress(ctx, tx, address)
			if err != nil {
				return err
			}
			if !isKnown || reported[wallet.ID] {
				continue
			}
			reported[wallet.ID] = true
			rose := contract.WalletBalanceRose{WalletID: wallet.ID, Address: wallet.Address}
			if err := emit(ctx, tx, wallet.ID, events.BySystem(), rose); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a App) OnBalanceRose(
	kind identity.OwnerKind, run func(ctx context.Context, wallet identity.Wallet) error,
) func(ctx context.Context, event events.Envelope) error {
	return func(ctx context.Context, event events.Envelope) error {
		rose, err := events.Decode[contract.WalletBalanceRose](event.Event)
		if err != nil {
			return err
		}
		wallet, isKnown, err := a.Wallets.ByAddress(ctx, a.UoW, rose.Address)
		if err != nil || !isKnown || wallet.Owner.Kind != kind {
			return err
		}
		return run(ctx, wallet)
	}
}

func (a App) WatchDeposits(ctx context.Context) error {
	return errors.Join(a.expireOnrampLinks(ctx), a.eachWallet(ctx, identity.UserOwner, a.CreditDeposit))
}

func (a App) CreditDeposit(ctx context.Context, wallet identity.Wallet) error {
	return a.scan(ctx, wallet, a.credit)
}

func (a App) credit(ctx context.Context, tx *db.Tx, wallet identity.Wallet, in inflow) error {
	if in.Mint != a.USDC {
		return nil
	}
	userID, amount := wallet.Owner.ID, ledger.AmountFromBig(in.Amount)
	op, opening, err := a.Ledger.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpDeposit, Status: ledger.Credited,
		RequestKey: domain.DepositKey(in.signature, in.TokenAccount),
		UserID:     userID, Asset: a.USDC, Amount: amount,
	})
	if err != nil || opening == ledger.IsExisting {
		return err
	}
	if err := a.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.DepositTxn,
		Entries: shift(ledger.User(userID), ledger.External, ledger.Wallet, a.USDC, amount),
	}); err != nil {
		return err
	}
	return emit(ctx, tx, op.ID, events.BySystem(), contract.DepositCredited{
		OpID: op.ID, UserID: userID, Amount: amount.String(), Signature: in.signature,
	})
}
