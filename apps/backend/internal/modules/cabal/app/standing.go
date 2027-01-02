package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) OnUserDeleted(ctx context.Context, tx *db.Tx, event events.Event) error {
	deleted, err := events.Decode[identity.UserDeleted](event)
	if err != nil {
		return err
	}
	return eachCabalOf(ctx, tx, deleted.UserID, func(member store.GetMemberRow) error {
		return a.depart(ctx, tx, member, uuid.Nil, events.BySystem())
	})
}

func (a App) OnUserStatusChanged(ctx context.Context, tx *db.Tx, event events.Event) error {
	changed, err := events.Decode[identity.UserAccountStatusChanged](event)
	if err != nil {
		return err
	}
	standing, err := a.People.Standing(ctx, tx, changed.UserID)
	if err != nil || standing != identity.Banned {
		return err
	}
	return eachCabalOf(ctx, tx, changed.UserID, func(member store.GetMemberRow) error {
		if member.Role != store.MemberRoleCreator {
			return nil
		}
		heirs, err := a.heirs(ctx, tx, member)
		if err != nil || len(heirs.active) == 0 {
			return err
		}
		if _, err := store.New(tx).SetMemberRole(ctx, store.SetMemberRoleParams{
			CabalID: member.CabalID, UserID: member.UserID, Role: store.MemberRoleMember,
		}); err != nil {
			return errs.Wrap(err, "take the creator role")
		}
		return crown(ctx, tx, member.CabalID, heirs.first(), events.BySystem())
	})
}

func eachCabalOf(
	ctx context.Context, tx *db.Tx, userID uuid.UUID, do func(member store.GetMemberRow) error,
) error {
	cabalIDs, err := store.New(tx).ListOpenCabalIDsOfUser(ctx, userID)
	if err != nil {
		return errs.Wrap(err, "list cabals of user")
	}
	for _, cabalID := range cabalIDs {
		if _, err := lockCabal(ctx, tx, cabalID); err != nil {
			return err
		}
		member, err := findMember(ctx, tx, cabalID, userID)
		if err != nil {
			return err
		}
		if err := do(member); err != nil {
			return err
		}
	}
	return nil
}
