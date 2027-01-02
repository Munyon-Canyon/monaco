package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Access struct {
	CabalID uuid.UUID
	UserID  uuid.UUID
	ActorID uuid.UUID
}

func (a App) InviteMember(ctx context.Context, cabalID, creatorID uuid.UUID, handle string) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		cabal, err := lockOwnCabal(ctx, tx, cabalID, creatorID)
		if err != nil {
			return err
		}
		if cabal.Status != store.CabalStatusActive {
			return cabalBanned()
		}
		person, err := a.People.ByHandle(ctx, tx, handle)
		if err != nil {
			return err
		}
		isBlocked, err := a.Blocks.IsBlockedEither(ctx, tx, creatorID, person.ID)
		if err != nil {
			return err
		}
		if isBlocked {
			return errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
		}
		member, err := findMember(ctx, tx, cabalID, person.ID)
		if err != nil {
			return err
		}
		if err := addPending(ctx, tx, store.UpsertMemberParams{
			CabalID: cabalID, UserID: person.ID, Role: store.MemberRoleMember, Status: store.MemberStatusInvited,
			InvitedBy: pgtype.UUID{Bytes: creatorID, Valid: true},
		}, member); err != nil {
			return err
		}
		return emit(ctx, tx, cabalID, events.ByUser(creatorID), contract.CabalAccessRequested{
			CabalID: cabalID, UserID: person.ID, Kind: contract.Invite,
		})
	})
}

func (a App) DecideAccess(ctx context.Context, access Access, isAccepted bool) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		personErr := a.lockActivePerson(ctx, tx, access.UserID)
		if code := errs.CodeOf(
			personErr,
		); personErr != nil && code != errs.Unauthorized &&
			code != identity.UserNotFound {
			return personErr
		}
		cabal, member, err := lockAccess(ctx, tx, access)
		if err != nil {
			return err
		}
		decider := store.MemberStatusRequested
		if access.ActorID == access.UserID {
			decider = store.MemberStatusInvited
		}
		switch {
		case decider == store.MemberStatusInvited && isLapsed(member):
			return inviteExpired()
		case member.Status != decider:
			return notPending()
		case !isAccepted:
			return settle(ctx, tx, member, access.ActorID, contract.Refused)
		case cabal.Status != store.CabalStatusActive:
			return cabalBanned()
		case personErr != nil && decider == store.MemberStatusInvited:
			return personErr
		case personErr != nil:
			return notPending()
		}
		actor := events.ByUser(access.ActorID)
		if err := emit(ctx, tx, cabal.ID, actor, contract.CabalAccessDecided{
			CabalID: cabal.ID, UserID: member.UserID, Decision: contract.Accepted,
		}); err != nil {
			return err
		}
		return activate(ctx, tx, cabal, member, actor)
	})
}

func (a App) RevokeAccess(ctx context.Context, access Access) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		_, member, err := lockAccess(ctx, tx, access)
		if errs.CodeOf(err) == contract.NotCabalCreator {
			return cannotRevoke()
		}
		if err != nil {
			return err
		}
		started := store.MemberStatusInvited
		if access.ActorID == access.UserID {
			started = store.MemberStatusRequested
		}
		switch member.Status {
		case started:
			return settle(ctx, tx, member, access.ActorID, contract.Revoked)
		case store.MemberStatusInvited, store.MemberStatusRequested:
			return cannotRevoke()
		case store.MemberStatusActive, store.MemberStatusRemoved, store.MemberStatusExpired:
		}
		return notPending()
	})
}

func (a App) ExpireInvites(ctx context.Context) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		expired, err := store.New(tx).ExpireInvites(ctx)
		if err != nil {
			return errs.Wrap(err, "expire invites")
		}
		for _, row := range expired {
			if err := emit(ctx, tx, row.CabalID, events.BySystem(), contract.CabalAccessDecided{
				CabalID: row.CabalID, UserID: row.UserID, Decision: contract.Expired,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func lockAccess(ctx context.Context, tx *db.Tx, access Access) (store.LockCabalRowRow, store.GetMemberRow, error) {
	cabal, err := lockCabal(ctx, tx, access.CabalID)
	if err == nil && access.ActorID != access.UserID {
		err = requireCreator(ctx, tx, access.CabalID, access.ActorID)
	}
	if err != nil {
		return cabal, store.GetMemberRow{}, err
	}
	member, err := findMember(ctx, tx, access.CabalID, access.UserID)
	return cabal, member, err
}

func settle(
	ctx context.Context, tx *db.Tx, member store.GetMemberRow, actorID uuid.UUID, decision contract.Decision,
) error {
	removed, err := store.New(tx).RemoveMember(ctx, store.RemoveMemberParams{
		CabalID: member.CabalID, UserID: member.UserID, FromStatus: member.Status,
	})
	if err != nil {
		return errs.Wrap(err, "remove pending member")
	}
	if removed == 0 {
		return notPending()
	}
	return emit(ctx, tx, member.CabalID, events.ByUser(actorID), contract.CabalAccessDecided{
		CabalID: member.CabalID, UserID: member.UserID, Decision: decision,
	})
}

func isLapsed(member store.GetMemberRow) bool {
	return member.Status == store.MemberStatusExpired ||
		member.Status == store.MemberStatusInvited && !member.IsOpenInvite
}

func inviteExpired() error {
	return errs.NewCode(errs.Conflict, contract.InviteExpired, "the invite is past its seven days")
}

func notPending() error {
	return errs.NewCode(
		errs.Conflict,
		contract.AccessRequestNotPending,
		"nothing is waiting for this person's decision",
	)
}

func cannotRevoke() error {
	return errs.NewCode(errs.Forbidden, contract.CannotRevokeAccess, "only the side that started it may withdraw it")
}
