package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Holding struct {
	HasShares     bool
	HasCash       bool
	IsMoneyMoving bool
}

type Balances interface {
	LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error
	Holding(ctx context.Context, tx *db.Tx, userID uuid.UUID) (Holding, error)
}

type PhotoStore interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	URL(key string) string
}

type App struct {
	UoW      *db.UnitOfWork
	Privy    auth.Privy
	Balances Balances
	Photos   PhotoStore
	Uploads  *UploadLimit
}

type Me struct {
	ID            uuid.UUID
	Handle        string
	DisplayName   string
	PhotoURL      string
	WalletAddress string
}

func (a App) Authenticate(ctx context.Context, token string) (uuid.UUID, error) {
	privyUserID, err := a.Privy.VerifyToken(ctx, token)
	if err != nil {
		return uuid.Nil, privyError(err, "verify token")
	}
	user, err := store.New(a.UoW).GetUserByPrivyID(ctx, privyUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errs.New(errs.Unauthorized, "the person has not signed in yet")
	}
	if err != nil {
		return uuid.Nil, errs.Wrap(err, "find the signed-in user")
	}
	if user.DeletedAt.Valid {
		return uuid.Nil, accountDeleted()
	}
	return user.ID, nil
}

func (a App) me(ctx context.Context, q db.Querier, userID uuid.UUID) (Me, error) {
	row, err := store.New(q).GetMe(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Me{}, accountDeleted()
	}
	if err != nil {
		return Me{}, errs.Wrap(err, "read profile")
	}
	me := Me{ID: row.ID, Handle: row.Handle.String, DisplayName: row.DisplayName, WalletAddress: row.Address}
	if row.PhotoKey.Valid {
		me.PhotoURL = a.Photos.URL(row.PhotoKey.String)
	}
	return me, nil
}

func emit(ctx context.Context, tx *db.Tx, userID uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(userID.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func accountDeleted() error {
	return errs.NewCode(errs.Forbidden, contract.AccountDeleted, "the account is deleted")
}

func privyError(err error, msg string) error {
	if errs.ClassOf(err) == errs.Unavailable {
		return errs.WrapCode(err, errs.Unavailable, contract.PrivyUnavailable, msg)
	}
	return errs.Wrap(err, msg)
}
