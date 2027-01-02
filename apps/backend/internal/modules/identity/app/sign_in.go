package app

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) SignIn(ctx context.Context, token string) (Me, error) {
	privyUserID, err := a.Privy.VerifyToken(ctx, token)
	if err != nil {
		return Me{}, privyError(err, "verify token")
	}
	methods, err := a.Privy.LoginMethods(ctx, privyUserID)
	if err != nil {
		return Me{}, privyError(err, "read login methods")
	}
	if !slices.ContainsFunc(methods, isAllowed) {
		return Me{}, errs.NewCode(errs.Forbidden, contract.LoginMethodNotAllowed, "sign in with email, Apple or Google")
	}
	user, err := store.New(a.UoW).GetUserByPrivyID(ctx, privyUserID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return a.signUp(ctx, privyUserID)
	case err != nil:
		return Me{}, errs.Wrap(err, "find user")
	case user.DeletedAt.Valid:
		return Me{}, accountDeleted()
	}
	return a.me(ctx, a.UoW, user.ID)
}

func (a App) signUp(ctx context.Context, privyUserID string) (Me, error) {
	wallet, err := a.Privy.FindOrCreateWallet(ctx, privyUserID)
	if err != nil {
		return Me{}, privyError(err, "create wallet")
	}
	var me Me
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		userID, err := insertUser(ctx, tx, privyUserID, wallet)
		if err != nil {
			return err
		}
		me, err = a.me(ctx, tx, userID)
		return err
	})
	return me, err
}

func insertUser(ctx context.Context, tx *db.Tx, privyUserID string, wallet auth.Wallet) (uuid.UUID, error) {
	q := store.New(tx)
	userID, err := q.InsertUser(ctx, privyUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		winner, err := q.GetUserByPrivyID(ctx, privyUserID)
		if err == nil && winner.DeletedAt.Valid {
			return uuid.Nil, accountDeleted()
		}
		return winner.ID, errs.Wrap(err, "find the user a parallel sign-in created")
	}
	if err != nil {
		return uuid.Nil, errs.Wrap(err, "insert user")
	}
	if _, err := q.InsertUserWallet(ctx, store.InsertUserWalletParams{
		UserID: userID, PrivyWalletID: wallet.ID, Address: wallet.Address,
	}); err != nil {
		return uuid.Nil, errs.Wrap(err, "insert wallet")
	}
	return userID, emit(ctx, tx, userID, events.ByUser(userID), contract.UserCreated{UserID: userID})
}

func isAllowed(method auth.LoginMethod) bool {
	return method == auth.Email || method == auth.Apple || method == auth.Google
}
