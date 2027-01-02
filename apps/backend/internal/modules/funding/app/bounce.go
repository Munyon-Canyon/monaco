package app

import (
	"context"
	"errors"
	"log/slog"
	"math/big"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const maxBounceAttempts = 3

func (a App) DetectExternalDeposit(ctx context.Context, wallet identity.Wallet) error {
	return a.scan(ctx, wallet, a.quarantine)
}

func (a App) quarantine(ctx context.Context, tx *db.Tx, wallet identity.Wallet, in inflow) error {
	listing, isListed, err := a.listing(ctx, tx, in.Mint)
	if err != nil {
		return err
	}
	status, held := ledger.Detected, errs.Code("")
	switch {
	case !isListed:
		status, held = ledger.Held, contract.UnknownAsset
	case listing.IsDust(in.Amount):
		status, held = ledger.Held, contract.Dust
	case in.sender == "":
		status, held = ledger.Held, contract.SenderUnknown
	}
	cabalID, amount := wallet.Owner.ID, ledger.AmountFromBig(in.Amount)
	want := ledger.OpenOp{
		Kind: ledger.OpBounce, Status: status, RequestKey: domain.BounceKey(in.signature, in.TokenAccount),
		CabalID: cabalID, Asset: in.Mint, Units: amount, Destination: in.sender, Detail: opDetail{Failure: held},
	}
	if in.Mint == a.USDC {
		want.Amount, want.Units = amount, ledger.Amount{}
	}
	op, opening, err := a.Ledger.Open(ctx, tx, want)
	if err != nil || opening == ledger.IsExisting || !isListed {
		return err
	}
	if err := a.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.BounceDetect,
		Entries: shift(ledger.Cabal(cabalID), ledger.External, ledger.Quarantine, in.Mint, amount),
	}); err != nil || status == ledger.Held {
		return err
	}
	return emit(ctx, tx, op.ID, events.BySystem(), contract.ExternalDepositDetected{
		OpID: op.ID, CabalID: cabalID, Asset: in.Mint, Amount: amount.String(), Sender: in.sender,
	})
}

func (a App) listing(ctx context.Context, q db.Querier, mint string) (domain.Listing, bool, error) {
	if mint == a.USDC {
		return domain.USDCListing(), true, nil
	}
	id, err := store.New(q).FindAssetByMint(ctx, mint)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Listing{}, false, nil
	}
	if err != nil {
		return domain.Listing{}, false, errs.Wrap(err, "find asset by mint")
	}
	asset, err := a.Assets.Asset(ctx, q, id)
	if err != nil {
		return domain.Listing{}, false, err
	}
	prices, err := a.Prices.Latest(ctx, q, []uuid.UUID{id})
	if err != nil {
		return domain.Listing{}, false, err
	}
	listing := domain.Listing{Decimals: int(asset.Decimals)}
	if price, isPriced := prices[id]; isPriced {
		shares := asset.SharesPerToken(a.Now())
		micros := new(big.Int).Mul(price.MicrosPerShare, big.NewInt(shares.Num))
		listing.MicrosPerToken = micros.Div(micros, big.NewInt(shares.Den))
	}
	return listing, true, nil
}

func (a App) Bounce(ctx context.Context, event events.Envelope) error {
	detected, err := events.Decode[contract.ExternalDepositDetected](event.Event)
	if err != nil {
		return err
	}
	return a.sendBounce(ctx, ledger.Op{ID: detected.OpID})
}

func (a App) sendBounce(ctx context.Context, op ledger.Op) error {
	err := a.Cycle.Send(ctx, op.ID, bounce{a})
	if errs.CodeOf(err) == ledger.LeaseLost {
		return nil
	}
	return err
}

func (a App) confirmBounce(ctx context.Context, op ledger.Op) error {
	if err := a.Cycle.Confirm(ctx, op.ID, bounce{a}); err != nil {
		return err
	}
	op, err := a.Reader.Op(ctx, a.UoW, op.ID)
	if err == nil && op.Status == ledger.Failed {
		a.Log.ErrorContext(ctx, "bounce failed, the money waits in quarantine",
			slog.String("op_id", op.ID.String()), slog.String("cabal_id", op.CabalID.String()))
	}
	return err
}

func (a App) retryBounce(ctx context.Context, op ledger.Op) error {
	attempts, err := a.Reader.ChainTxs(ctx, a.UoW, op.ID)
	if err != nil || len(attempts) >= maxBounceAttempts {
		return err
	}
	isRetried := false
	err = a.UoW.Do(ctx, func(tx *db.Tx) (err error) {
		isRetried, err = a.Ledger.Retry(ctx, tx, op.ID)
		return err
	})
	if err != nil || !isRetried {
		return err
	}
	return a.sendBounce(ctx, op)
}

type bounce struct{ app App }

func quantity(op ledger.Op) ledger.Amount { return op.Amount.Add(op.Units) }

func (b bounce) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	return b.app.signTransfer(ctx, identity.OfCabal(op.CabalID), op, quantity(op))
}

func (bounce) Submitted(context.Context, *db.Tx, ledger.Op, string) error { return nil }

func (b bounce) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	attempt, err := b.app.lastAttempt(ctx, tx, op)
	if err != nil {
		return err
	}
	if err := b.app.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.BounceLand,
		Entries: shift(ledger.Cabal(op.CabalID), ledger.Quarantine, ledger.External, op.Asset, quantity(op)),
	}); err != nil {
		return err
	}
	noFailure := map[string]string{"failure": ""}
	if err := b.app.move(ctx, tx, op, ledger.Submitted, ledger.Bounced, noFailure); err != nil {
		return err
	}
	return emit(ctx, tx, op.ID, events.BySystem(), contract.ExternalDepositBounced{
		OpID: op.ID, Signature: attempt.Signature,
	})
}

func (b bounce) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.ChainResult) error {
	attempt, err := b.app.lastAttempt(ctx, tx, op)
	if err != nil {
		return err
	}
	if err := b.app.Signer.ReleaseSponsorship(ctx, tx, attempt.ID); err != nil {
		return err
	}
	return b.app.move(ctx, tx, op, ledger.Submitted, ledger.Failed, opDetail{Failure: contract.BounceFailed})
}
