package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Preview struct {
	Cabal       contract.Cabal
	MemberCount int64
}

func (a App) PreviewJoinCode(ctx context.Context, by Guesser, code string) (Preview, error) {
	cabalID, err := a.findByCode(ctx, by, code)
	if err != nil {
		return Preview{}, err
	}
	cabal, err := a.Reader().Cabal(ctx, a.UoW, cabalID)
	if err != nil {
		return Preview{}, err
	}
	if cabal.Status != contract.Active {
		return Preview{}, cabalBanned()
	}
	count, err := countMembers(ctx, a.UoW, cabalID)
	return Preview{Cabal: cabal, MemberCount: count}, err
}

type Joined struct {
	CabalID  uuid.UUID
	IsMember bool
}

func (a App) JoinCabal(ctx context.Context, by Guesser, code string) (Joined, error) {
	cabalID, err := a.findByCode(ctx, by, code)
	if err != nil {
		return Joined{}, err
	}
	joined := Joined{CabalID: cabalID}
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.lockActivePerson(ctx, tx, by.UserID); err != nil {
			return err
		}
		cabal, err := lockCabal(ctx, tx, cabalID)
		if err != nil {
			return err
		}
		if cabal.Status != store.CabalStatusActive {
			return cabalBanned()
		}
		if _, err := countMembers(ctx, tx, cabalID); err != nil {
			return err
		}
		joined.IsMember, err = enter(ctx, tx, cabal, by.UserID)
		return err
	})
	return joined, err
}

func enter(ctx context.Context, tx *db.Tx, cabal store.LockCabalRowRow, userID uuid.UUID) (bool, error) {
	member, err := findMember(ctx, tx, cabal.ID, userID)
	if err != nil {
		return false, err
	}
	if member.IsOpenInvite {
		return true, activate(ctx, tx, cabal, member, events.ByUser(userID))
	}
	if err := addPending(ctx, tx, store.UpsertMemberParams{
		CabalID: cabal.ID, UserID: userID, Role: store.MemberRoleMember, Status: store.MemberStatusRequested,
	}, member); err != nil {
		return false, err
	}
	if cabal.JoinMode == store.JoinModeRequest {
		return false, emit(ctx, tx, cabal.ID, events.ByUser(userID), contract.CabalAccessRequested{
			CabalID: cabal.ID, UserID: userID, Kind: contract.JoinRequest,
		})
	}
	member = store.GetMemberRow{CabalID: cabal.ID, UserID: userID, Status: store.MemberStatusRequested}
	return true, activate(ctx, tx, cabal, member, events.ByUser(userID))
}

func addPending(ctx context.Context, tx *db.Tx, row store.UpsertMemberParams, current store.GetMemberRow) error {
	if current.Status == store.MemberStatusActive {
		return errs.NewCode(errs.Conflict, contract.AlreadyMember, "the person is already a member")
	}
	added, err := store.New(tx).UpsertMember(ctx, row)
	if err != nil {
		return errs.Wrap(err, "add pending member")
	}
	if added == 0 {
		return errs.NewCode(errs.Conflict, contract.RequestPending, "a request or an invite is already open")
	}
	return nil
}

func activate(
	ctx context.Context, tx *db.Tx, cabal store.LockCabalRowRow, member store.GetMemberRow, actor events.Actor,
) error {
	activated, err := store.New(tx).ActivateMember(ctx, store.ActivateMemberParams{
		CabalID: cabal.ID, UserID: member.UserID, FromStatus: member.Status,
		CanVote: cabal.VoterMode == store.VoterModeAll,
	})
	if err != nil {
		return errs.Wrap(err, "activate member")
	}
	if activated == 0 {
		return inviteExpired()
	}
	return emit(ctx, tx, cabal.ID, actor, contract.CabalMemberJoined{CabalID: cabal.ID, UserID: member.UserID})
}

func countMembers(ctx context.Context, q db.Querier, cabalID uuid.UUID) (int64, error) {
	count, err := store.New(q).CountActiveMembers(ctx, cabalID)
	if err == nil && count == 0 {
		return 0, joinCodeUnknown()
	}
	return count, errs.Wrap(err, "count members")
}

func joinCodeUnknown() error {
	return errs.NewCode(errs.NotFound, contract.JoinCodeUnknown, "no cabal has this join code")
}

func (a App) findByCode(ctx context.Context, by Guesser, code string) (uuid.UUID, error) {
	if !a.Guesses.take(by) {
		return uuid.Nil, errs.New(errs.RateLimited, "too many unknown join codes in an hour")
	}
	id, err := store.New(a.UoW).GetCabalIDByJoinCode(ctx, strings.ToUpper(strings.TrimSpace(code)))
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, joinCodeUnknown()
	}
	a.Guesses.refund(by)
	return id, errs.Wrap(err, "find cabal by join code")
}
