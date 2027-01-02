package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Wallets struct{}

func (Wallets) Get(ctx context.Context, q db.Querier, owner contract.WalletOwner) (contract.Wallet, error) {
	read := store.New(q).GetUserWallet
	if owner.Kind == contract.CabalOwner {
		read = store.New(q).GetPotWallet
	}
	row, err := read(ctx, owner.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Wallet{}, errs.New(errs.NotFound, "the "+string(owner.Kind)+" has no wallet")
	}
	if err != nil {
		return contract.Wallet{}, errs.Wrap(err, "read wallet")
	}
	return walletOf(row)
}

func (Wallets) ByAddress(ctx context.Context, q db.Querier, address string) (contract.Wallet, bool, error) {
	row, err := store.New(q).GetWalletByAddress(ctx, address)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Wallet{}, false, nil
	}
	if err != nil {
		return contract.Wallet{}, false, errs.Wrap(err, "find wallet by address")
	}
	wallet, err := walletOf(row)
	return wallet, err == nil, err
}

func (Wallets) List(
	ctx context.Context, q db.Querier, kind contract.OwnerKind, after uuid.UUID, limit int32,
) ([]contract.Wallet, error) {
	rows, err := store.New(q).ListWallets(ctx, store.ListWalletsParams{
		OwnerKind: store.OwnerKind(kind), AfterID: after, MaxRows: limit,
	})
	if err != nil {
		return nil, errs.Wrap(err, "list wallets")
	}
	wallets := make([]contract.Wallet, 0, len(rows))
	for _, row := range rows {
		wallet, err := walletOf(row)
		if err != nil {
			return nil, err
		}
		wallets = append(wallets, wallet)
	}
	return wallets, nil
}

func (Wallets) AttachPotWallet(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, wallet auth.Wallet) error {
	return errs.Wrap(store.New(tx).InsertPotWallet(ctx, store.InsertPotWalletParams{
		CabalID: cabalID, PrivyWalletID: wallet.ID, Address: wallet.Address,
	}), "attach pot wallet")
}

func (Wallets) AdvanceCursor(ctx context.Context, tx *db.Tx, move contract.CursorMove) (bool, error) {
	moved, err := store.New(tx).AdvanceWalletCursor(ctx, store.AdvanceWalletCursorParams{
		ID: move.WalletID, TokenAccount: move.TokenAccount, Signature: move.To,
		PreviousSignature: pgtype.Text{String: move.From, Valid: move.From != ""},
	})
	return moved == 1, errs.Wrap(err, "advance wallet cursor")
}

func walletOf(row store.Wallet) (contract.Wallet, error) {
	wallet := contract.Wallet{
		ID: row.ID, Owner: contract.OfUser(row.UserID.Bytes), PrivyWalletID: row.PrivyWalletID, Address: row.Address,
	}
	if row.CabalID.Valid {
		wallet.Owner = contract.OfCabal(row.CabalID.Bytes)
	}
	return wallet, errs.Wrap(json.Unmarshal(row.Cursors, &wallet.Cursors), "decode wallet cursors")
}
