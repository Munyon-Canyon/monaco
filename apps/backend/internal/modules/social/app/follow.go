package app

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Follows struct{}

func (Follows) Following(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListFollowing(ctx, userID)
	return ids, errs.Wrap(err, "list following")
}

func (a App) Follow(ctx context.Context, followerID, followeeID uuid.UUID, source domain.FollowSource) error {
	if followerID == followeeID {
		return errs.NewCode(errs.InvalidInput, contract.CannotFollowSelf, "a person cannot follow themselves")
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		standing, err := a.requireExists(ctx, tx, followeeID)
		if err != nil {
			return err
		}
		if standing == identity.Banned {
			return errs.NewCode(errs.Conflict, contract.UserBanned, "the person is banned")
		}
		if err := lockPair(ctx, tx, followerID, followeeID); err != nil {
			return err
		}
		isBlocked, err := a.Blocks.IsBlockedEither(ctx, tx, followerID, followeeID)
		if err != nil {
			return err
		}
		if isBlocked {
			return errs.NewCode(errs.Forbidden, contract.FollowBlocked, "one of the two blocked the other")
		}
		added, err := store.New(tx).InsertFollow(ctx, store.InsertFollowParams{
			FollowerID: followerID, FolloweeID: followeeID, Source: store.FollowSource(source),
		})
		if err != nil || added == 0 {
			return errs.Wrap(err, "follow")
		}
		return emit(ctx, tx, followerID, events.ByUser(followerID), contract.FollowCreated{
			FollowerID: followerID, FolloweeID: followeeID, Source: string(source),
		})
	})
}

func (a App) Unfollow(ctx context.Context, followerID, followeeID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		removed, err := store.New(tx).DeleteFollow(ctx, store.DeleteFollowParams{
			FollowerID: followerID, FolloweeID: followeeID,
		})
		if err != nil || removed == 0 {
			return errs.Wrap(err, "unfollow")
		}
		return emit(ctx, tx, followerID, events.ByUser(followerID), contract.FollowRemoved{
			FollowerID: followerID, FolloweeID: followeeID,
		})
	})
}

func (a App) BlockUser(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	if blockerID == blockedID {
		return errs.NewCode(errs.InvalidInput, contract.CannotBlockSelf, "a person cannot block themselves")
	}
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if _, err := a.requireExists(ctx, tx, blockedID); err != nil {
			return err
		}
		if err := lockPair(ctx, tx, blockerID, blockedID); err != nil {
			return err
		}
		isNew, err := a.Blocks.Block(ctx, tx, blockerID, blockedID)
		if err != nil || !isNew {
			return err
		}
		ended, err := store.New(tx).DeleteFollowsBetween(ctx, store.DeleteFollowsBetweenParams{
			UserA: blockerID, UserB: blockedID,
		})
		if err != nil {
			return errs.Wrap(err, "end follows")
		}
		blocker := events.ByUser(blockerID)
		for _, follow := range ended {
			if err := emit(ctx, tx, follow.FollowerID, blocker, contract.FollowRemoved(follow)); err != nil {
				return err
			}
		}
		return emit(ctx, tx, blockerID, blocker, contract.BlockCreated{BlockerID: blockerID, BlockedID: blockedID})
	})
}

func (a App) UnblockUser(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		wasBlocked, err := a.Blocks.Unblock(ctx, tx, blockerID, blockedID)
		if err != nil || !wasBlocked {
			return err
		}
		return emit(ctx, tx, blockerID, events.ByUser(blockerID), contract.BlockRemoved{
			BlockerID: blockerID, BlockedID: blockedID,
		})
	})
}

func lockPair(ctx context.Context, tx *db.Tx, a, b uuid.UUID) error {
	return errs.Wrap(store.New(tx).LockPair(ctx, store.LockPairParams{UserA: a, UserB: b}), "lock two people")
}
