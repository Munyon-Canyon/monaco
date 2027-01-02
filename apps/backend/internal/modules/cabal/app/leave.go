package app

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) LeaveCabal(ctx context.Context, cabalID, userID, successorID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := tx.Lock(ctx, db.CabalLock, cabalID); err != nil {
			return err
		}
		if err := a.Balances.LockUser(ctx, tx, userID); err != nil {
			return errs.Wrap(err, "lock user")
		}
		if _, err := lockCabal(ctx, tx, cabalID); err != nil && errs.CodeOf(err) != contract.CabalNotFound {
			return err
		}
		member, err := findMember(ctx, tx, cabalID, userID)
		if err != nil {
			return err
		}
		if member.Status != store.MemberStatusActive {
			return errs.NewCode(errs.Forbidden, contract.NotCabalMember, "the person is not a member")
		}
		if err := a.requireCashedOut(ctx, tx, member); err != nil {
			return err
		}
		return a.depart(ctx, tx, member, successorID, events.ByUser(userID))
	})
}

func (a App) requireCashedOut(ctx context.Context, tx *db.Tx, member store.GetMemberRow) error {
	holding, err := a.Balances.Holding(ctx, tx, member.UserID)
	if err != nil {
		return errs.Wrap(err, "read the person's shares")
	}
	pot, err := a.Pots.Snapshot(ctx, tx, member.CabalID)
	if err != nil {
		return errs.Wrap(err, "value the pot")
	}
	if !pot.IsPriced {
		return errs.NewCode(errs.Unavailable, market.PriceUnavailable, "a stock in the pot has no fresh price")
	}
	stake := domain.StakeValue(holding.Shares[member.CabalID], pot.TotalShares, pot.Value)
	if holding.IsPotMoneyMoving || domain.IsWorthHolding(stake) {
		return errs.NewCode(errs.Conflict, contract.LeaveHoldsShares, "the person holds shares or money is moving")
	}
	count, err := store.New(tx).CountActiveMembers(ctx, member.CabalID)
	if err != nil {
		return errs.Wrap(err, "count members")
	}
	if count == 1 && domain.IsWorthHolding(pot.Value) {
		return errs.NewCode(errs.Conflict, contract.LeaveLastMemberPotNotEmpty, "the pot still holds value")
	}
	return nil
}

func (a App) depart(
	ctx context.Context, tx *db.Tx, member store.GetMemberRow, successorID uuid.UUID, actor events.Actor,
) error {
	q := store.New(tx)
	if _, err := q.RemoveMember(ctx, store.RemoveMemberParams{
		CabalID: member.CabalID, UserID: member.UserID, FromStatus: member.Status,
	}); err != nil {
		return errs.Wrap(err, "remove member")
	}
	if member.Status != store.MemberStatusActive {
		return nil
	}
	if err := emit(ctx, tx, member.CabalID, actor, contract.CabalMemberLeft{
		CabalID: member.CabalID, UserID: member.UserID,
	}); err != nil {
		return err
	}
	if member.Role != store.MemberRoleCreator {
		return nil
	}
	heirs, err := a.heirs(ctx, tx, member)
	if err != nil {
		return err
	}
	heir := successorID
	if heir == uuid.Nil {
		heir = heirs.first()
	} else if !slices.Contains(heirs.active, successorID) {
		return errs.New(errs.InvalidInput, "the successor is not an active member in good standing")
	}
	if heir == uuid.Nil {
		return errs.Wrap(q.RemovePendingMembers(ctx, member.CabalID), "close open invites and requests")
	}
	return crown(ctx, tx, member.CabalID, heir, actor)
}

type heirs struct {
	active []uuid.UUID
	banned []uuid.UUID
}

func (h heirs) first() uuid.UUID {
	for _, id := range slices.Concat(h.active, h.banned) {
		return id
	}
	return uuid.Nil
}

func (a App) heirs(ctx context.Context, tx *db.Tx, leaving store.GetMemberRow) (heirs, error) {
	ids, err := store.New(tx).ListSuccessors(ctx, store.ListSuccessorsParams{
		CabalID: leaving.CabalID, LeavingUserID: leaving.UserID,
	})
	if err != nil {
		return heirs{}, errs.Wrap(err, "list successors")
	}
	profiles, err := a.People.Profiles(ctx, tx, ids)
	if err != nil {
		return heirs{}, err
	}
	var found heirs
	for _, id := range ids {
		switch profiles[id].Standing {
		case identity.Active:
			found.active = append(found.active, id)
		case identity.Banned:
			found.banned = append(found.banned, id)
		case identity.Deleted:
		}
	}
	return found, nil
}

func crown(ctx context.Context, tx *db.Tx, cabalID, heir uuid.UUID, actor events.Actor) error {
	q := store.New(tx)
	if _, err := q.SetMemberRole(ctx, store.SetMemberRoleParams{
		CabalID: cabalID, UserID: heir, Role: store.MemberRoleCreator,
	}); err != nil {
		return errs.Wrap(err, "give the creator role")
	}
	if _, err := q.SetCabalCreator(ctx, store.SetCabalCreatorParams{ID: cabalID, CreatorID: heir}); err != nil {
		return errs.Wrap(err, "set creator")
	}
	return emit(ctx, tx, cabalID, actor, contract.CabalUpdated{CabalID: cabalID})
}
