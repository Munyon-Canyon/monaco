package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const (
	freshSignInFor    = 5 * time.Minute
	authorizationFor  = 10 * time.Minute
	stepUpAboveMicros = 1_000_000_000
	signInClockSkew   = time.Minute
)

type WithdrawalRequest struct {
	UserID    uuid.UUID
	ClientKey string
	Amount    ledger.Amount
	Address   string
}

type Authorization struct {
	ID    uuid.UUID
	Until time.Time
}

type Withdrawal struct {
	ID      uuid.UUID
	Status  ledger.OpStatus
	Amount  ledger.Amount
	Address string
	Failure errs.Code
}

func (a App) AuthorizeWithdrawal(
	ctx context.Context, want WithdrawalRequest, signedInAt time.Time,
) (Authorization, error) {
	now := a.Now()
	if age := now.Sub(signedInAt); age > freshSignInFor || age < -signInClockSkew {
		return Authorization{}, errs.NewCode(errs.Unauthorized, contract.ReauthRequired, "sign in again to withdraw")
	}
	if err := a.checkDestination(ctx, want); err != nil {
		return Authorization{}, err
	}
	until := now.Add(authorizationFor)
	var op ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) (err error) {
		op, _, err = a.openWithdrawal(ctx, tx, want, ledger.Authorized, opDetail{AuthorizedUntil: &until})
		return err
	})
	if err != nil {
		return Authorization{}, err
	}
	detail, err := detailOf(op)
	if err != nil || detail.AuthorizedUntil == nil {
		return Authorization{ID: op.ID, Until: now}, err
	}
	return Authorization{ID: op.ID, Until: *detail.AuthorizedUntil}, nil
}

func (a App) checkDestination(ctx context.Context, want WithdrawalRequest) error {
	wallet, isMonaco, err := a.Wallets.ByAddress(ctx, a.UoW, want.Address)
	if err != nil || !isMonaco {
		return err
	}
	if wallet.Owner == identity.OfUser(want.UserID) {
		return errs.NewCode(errs.InvalidInput, contract.WithdrawToOwnWallet, "that is your own Monaco wallet")
	}
	return domain.InvalidAddress()
}

func (a App) openWithdrawal(
	ctx context.Context, tx *db.Tx, want WithdrawalRequest, status ledger.OpStatus, detail opDetail,
) (ledger.Op, ledger.Opening, error) {
	return a.Ledger.Open(ctx, tx, ledger.OpenOp{
		Kind: ledger.OpWithdraw, Status: status, RequestKey: domain.WithdrawKey(want.UserID, want.ClientKey),
		UserID: want.UserID, Asset: a.USDC, Amount: want.Amount, Destination: want.Address, Detail: detail,
	})
}

func (a App) Withdraw(
	ctx context.Context, want WithdrawalRequest, authorizationID uuid.UUID,
) (Withdrawal, error) {
	if err := a.checkDestination(ctx, want); err != nil {
		return Withdrawal{}, err
	}
	var op ledger.Op
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Ledger.LockUser(ctx, tx, want.UserID); err != nil {
			return err
		}
		claim := a.claimWithoutStepUp
		if authorizationID != uuid.Nil {
			claim = func(ctx context.Context, tx *db.Tx, want WithdrawalRequest) (ledger.Op, bool, error) {
				return a.claimAuthorized(ctx, tx, want, authorizationID)
			}
		}
		var isClaimed bool
		var err error
		op, isClaimed, err = claim(ctx, tx, want)
		if err != nil || !isClaimed {
			return err
		}
		return a.hold(ctx, tx, op)
	})
	if err != nil {
		return Withdrawal{}, err
	}
	if err := a.sendWithdrawal(ctx, op); err != nil {
		return Withdrawal{}, err
	}
	op, err = a.Reader.Op(ctx, a.UoW, op.ID)
	if err != nil {
		return Withdrawal{}, err
	}
	detail, err := detailOf(op)
	return Withdrawal{
		ID: op.ID, Status: op.Status, Amount: op.Amount, Address: op.Destination, Failure: detail.Failure,
	}, err
}

func (a App) claimWithoutStepUp(
	ctx context.Context, tx *db.Tx, want WithdrawalRequest,
) (ledger.Op, bool, error) {
	isKnownAddress, err := store.New(tx).HasWithdrawnTo(ctx, store.HasWithdrawnToParams{
		UserID: want.UserID, Destination: want.Address,
	})
	if err != nil {
		return ledger.Op{}, false, errs.Wrap(err, "look for an earlier withdrawal to this address")
	}
	if !isKnownAddress || want.Amount.Cmp(ledger.NewAmount(stepUpAboveMicros)) > 0 {
		return ledger.Op{}, false, stepUpRequired()
	}
	op, opening, err := a.openWithdrawal(ctx, tx, want, ledger.Created, opDetail{})
	if err == nil && op.Status == ledger.Authorized {
		return ledger.Op{}, false, stepUpRequired()
	}
	return op, opening == ledger.IsNew, err
}

func (a App) claimAuthorized(
	ctx context.Context, tx *db.Tx, want WithdrawalRequest, authorizationID uuid.UUID,
) (ledger.Op, bool, error) {
	op, err := a.Reader.Op(ctx, tx, authorizationID)
	if errs.CodeOf(err) == errs.NotFound {
		return ledger.Op{}, false, stepUpRequired()
	}
	if err != nil {
		return ledger.Op{}, false, err
	}
	if op.Kind != ledger.OpWithdraw || op.UserID != want.UserID {
		return ledger.Op{}, false, stepUpRequired()
	}
	if op.Destination != want.Address || op.Amount.Cmp(want.Amount) != 0 {
		return ledger.Op{}, false, errs.NewCode(errs.Conflict, contract.StepUpMismatch,
			"the confirmation was for a different amount or address")
	}
	if op.Status != ledger.Authorized {
		return op, false, nil
	}
	detail, err := detailOf(op)
	if err != nil {
		return ledger.Op{}, false, err
	}
	if detail.AuthorizedUntil == nil || !a.Now().Before(*detail.AuthorizedUntil) {
		return ledger.Op{}, false, stepUpRequired()
	}
	isMoved, err := a.Ledger.Move(ctx, tx, op.ID, ledger.Authorized, ledger.Created, nil)
	return op, isMoved, err
}

func (a App) hold(ctx context.Context, tx *db.Tx, op ledger.Op) error {
	owner := ledger.User(op.UserID)
	balance, err := a.Reader.Balance(ctx, tx, owner, ledger.Wallet, op.Asset)
	if err != nil {
		return err
	}
	if balance.Cmp(op.Amount) < 0 {
		return errs.NewCode(errs.Conflict, contract.InsufficientFunds, "the wallet holds less than the withdrawal")
	}
	return a.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.WithdrawHold,
		Entries: shift(owner, ledger.Wallet, ledger.HeldCash, op.Asset, op.Amount),
	})
}

func (a App) sendWithdrawal(ctx context.Context, op ledger.Op) error {
	sendErr := a.Cycle.Send(ctx, op.ID, withdrawal{a})
	if sendErr == nil || errs.CodeOf(sendErr) == ledger.LeaseLost {
		return nil
	}
	if isPassing(sendErr) {
		a.Log.WarnContext(ctx, "withdrawal not sent yet, it is tried again",
			slog.String("op_id", op.ID.String()), slog.Any("error", sendErr))
		return nil
	}
	isReleased := false
	err := a.UoW.Do(ctx, func(tx *db.Tx) (err error) {
		if err := a.Ledger.LockUser(ctx, tx, op.UserID); err != nil {
			return err
		}
		isReleased, err = a.failWithdrawal(ctx, tx, op, ledger.Signing, errs.CodeOf(sendErr), "")
		return err
	})
	if err != nil || !isReleased {
		return err
	}
	return sendErr
}

func isPassing(err error) bool {
	return errs.ClassOf(err) == errs.Internal || errs.CodeOf(err) == errs.Unavailable
}

func (a App) failWithdrawal(
	ctx context.Context, tx *db.Tx, op ledger.Op, from ledger.OpStatus, failure errs.Code, signature string,
) (bool, error) {
	isMoved, err := a.Ledger.Move(ctx, tx, op.ID, from, ledger.Failed, opDetail{Failure: failure})
	if err != nil || !isMoved {
		return false, err
	}
	if err := a.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.WithdrawRelease,
		Entries: shift(ledger.User(op.UserID), ledger.HeldCash, ledger.Wallet, op.Asset, op.Amount),
	}); err != nil {
		return false, err
	}
	failed := contract.WithdrawalFailed{Withdrawal: withdrawalEvent(op, signature)}
	return true, emit(ctx, tx, op.ID, events.BySystem(), failed)
}

type withdrawal struct{ app App }

func (w withdrawal) Sign(ctx context.Context, op ledger.Op) (ledger.SignedTx, error) {
	return w.app.signTransfer(ctx, identity.OfUser(op.UserID), op, op.Amount)
}

func (withdrawal) Submitted(ctx context.Context, tx *db.Tx, op ledger.Op, signature string) error {
	submitted := contract.WithdrawalSubmitted{Withdrawal: withdrawalEvent(op, signature)}
	return emit(ctx, tx, op.ID, events.ByUser(op.UserID), submitted)
}

func (w withdrawal) Landed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.Landing) error {
	attempt, err := w.app.lastAttempt(ctx, tx, op)
	if err != nil {
		return err
	}
	if err := w.app.Ledger.Post(ctx, tx, ledger.Txn{
		OpID: op.ID, Kind: ledger.WithdrawLand,
		Entries: shift(ledger.User(op.UserID), ledger.HeldCash, ledger.External, op.Asset, op.Amount),
	}); err != nil {
		return err
	}
	if err := w.app.move(ctx, tx, op, ledger.Submitted, ledger.Confirmed, nil); err != nil {
		return err
	}
	confirmed := contract.WithdrawalConfirmed{Withdrawal: withdrawalEvent(op, attempt.Signature)}
	return emit(ctx, tx, op.ID, events.BySystem(), confirmed)
}

func (w withdrawal) Failed(ctx context.Context, tx *db.Tx, op ledger.Op, _ ledger.ChainResult) error {
	attempt, err := w.app.lastAttempt(ctx, tx, op)
	if err != nil {
		return err
	}
	if err := w.app.Signer.ReleaseSponsorship(ctx, tx, attempt.ID); err != nil {
		return err
	}
	_, err = w.app.failWithdrawal(ctx, tx, op, ledger.Submitted, contract.WithdrawFailed, attempt.Signature)
	return err
}

func (a App) signTransfer(
	ctx context.Context, owner identity.WalletOwner, op ledger.Op, amount ledger.Amount,
) (ledger.SignedTx, error) {
	wallet, err := a.Wallets.Get(ctx, a.UoW, owner)
	if err != nil {
		return ledger.SignedTx{}, err
	}
	signed, err := a.Signer.SignTransfer(ctx, Transfer{
		From: wallet, To: op.Destination, Mint: op.Asset, Amount: amount,
	})
	return signed, signerError(err, "sign transfer")
}

func withdrawalEvent(op ledger.Op, signature string) contract.Withdrawal {
	return contract.Withdrawal{
		OpID: op.ID, UserID: op.UserID, Amount: op.Amount.String(), Address: op.Destination, Signature: signature,
	}
}

func stepUpRequired() error {
	return errs.NewCode(errs.Forbidden, contract.StepUpRequired, "confirm this amount and address first")
}
