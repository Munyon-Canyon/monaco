package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func (a App) MuteFeedTarget(ctx context.Context, userID uuid.UUID, target domain.MuteTarget) error {
	if err := a.Limits.mutes.take(userID); err != nil {
		return err
	}
	_, err := store.New(a.UoW).InsertMute(ctx, muteRow(userID, target))
	if db.ViolatedConstraint(err) != "" {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "mute something that does not exist")
	}
	return errs.Wrap(err, "mute")
}

func (a App) UnmuteFeedTarget(ctx context.Context, userID uuid.UUID, target domain.MuteTarget) error {
	if err := a.Limits.mutes.take(userID); err != nil {
		return err
	}
	_, err := store.New(a.UoW).DeleteMute(ctx, store.DeleteMuteParams(muteRow(userID, target)))
	return errs.Wrap(err, "unmute")
}

func muteRow(userID uuid.UUID, target domain.MuteTarget) store.InsertMuteParams {
	row, id := store.InsertMuteParams{UserID: userID}, orNull(target.ID)
	switch target.Type {
	case domain.MuteKind:
		row.MutedKind = store.NullFeedItemKind{FeedItemKind: store.FeedItemKind(target.Kind), Valid: true}
	case domain.MuteCabal:
		row.MutedCabalID = id
	case domain.MuteAsset:
		row.MutedAssetID = id
	case domain.MuteUser:
		row.MutedUserID = id
	case domain.MuteItem:
		row.MutedFeedItemID = id
	}
	return row
}
