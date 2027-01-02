package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Stake struct {
	MemberMicros  int64
	PotMicros     int64
	IsMoneyMoving bool
}

type Treasury interface {
	LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error
	Stake(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID) (Stake, error)
}

type PotWallets interface {
	FindOrCreatePotWallet(ctx context.Context, key string) (auth.Wallet, error)
}

type PictureStore interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	URL(key string) string
}

type GlobalPause interface {
	IsOn(ctx context.Context, q db.Querier) (bool, error)
	Set(ctx context.Context, tx *db.Tx, isOn bool, adminID uuid.UUID) (isChanged bool, err error)
}

type App struct {
	UoW         *db.UnitOfWork
	People      identity.People
	Admins      identity.Admins
	Blocks      identity.Blocks
	Wallets     identity.Wallets
	PotWallets  PotWallets
	Treasury    Treasury
	Pictures    PictureStore
	GlobalPause GlobalPause
	Guesses     *GuessLimit
}

func (a App) lockActivePerson(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	if err := a.Treasury.LockUser(ctx, tx, userID); err != nil {
		return errs.Wrap(err, "lock user")
	}
	return a.requireActive(ctx, tx, userID)
}

func (a App) requireActive(ctx context.Context, q db.Querier, userID uuid.UUID) error {
	standing, err := a.People.Standing(ctx, q, userID)
	if err != nil {
		return err
	}
	if standing != identity.Active {
		return errs.NewCode(errs.Forbidden, errs.Unauthorized, "a banned or deleted person may not do this")
	}
	return nil
}

func lockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (store.LockCabalRowRow, error) {
	cabal, err := store.New(tx).LockCabalRow(ctx, cabalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return cabal, cabalNotFound()
	}
	return cabal, errs.Wrap(err, "lock cabal")
}

func lockOwnCabal(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID) (store.LockCabalRowRow, error) {
	cabal, err := lockCabal(ctx, tx, cabalID)
	if err != nil {
		return cabal, err
	}
	return cabal, requireCreator(ctx, tx, cabalID, userID)
}

func requireCreator(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) error {
	member, err := findMember(ctx, q, cabalID, userID)
	if err != nil {
		return err
	}
	if member.Role != store.MemberRoleCreator {
		return errs.NewCode(errs.Forbidden, contract.NotCabalCreator, "only the creator may do this")
	}
	return nil
}

func findMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (store.GetMemberRow, error) {
	member, err := store.New(q).GetMember(ctx, store.GetMemberParams{CabalID: cabalID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetMemberRow{}, nil
	}
	return member, errs.Wrap(err, "read member")
}

func emit(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, actor events.Actor, payloads ...events.Payload) error {
	for _, payload := range payloads {
		event, err := events.New(cabalID.String(), actor, payload)
		if err != nil {
			return err
		}
		if _, err := tx.Emit(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func cabalNotFound() error {
	return errs.NewCode(errs.NotFound, contract.CabalNotFound, "no such cabal")
}

func cabalBanned() error {
	return errs.NewCode(errs.Conflict, contract.CabalBanned, "the cabal is banned")
}
