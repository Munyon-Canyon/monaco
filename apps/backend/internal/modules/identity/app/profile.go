package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) SetHandle(ctx context.Context, userID uuid.UUID, handle domain.Handle) (Me, error) {
	return a.changeProfile(ctx, userID, func(q *store.Queries) (int64, error) {
		changed, err := q.SetHandle(ctx, store.SetHandleParams{ID: userID, Handle: string(handle)})
		if db.ViolatedConstraint(err) == "users_handle_key" {
			return 0, errs.WrapCode(err, errs.Conflict, contract.HandleTaken, "set handle")
		}
		return changed, err
	})
}

func (a App) UpdateProfile(ctx context.Context, userID uuid.UUID, name domain.DisplayName) (Me, error) {
	return a.changeProfile(ctx, userID, func(q *store.Queries) (int64, error) {
		return q.SetDisplayName(ctx, store.SetDisplayNameParams{ID: userID, DisplayName: string(name)})
	})
}

func (a App) UploadProfilePhoto(ctx context.Context, userID uuid.UUID, photo domain.Photo) (Me, error) {
	if !a.Uploads.take(userID) {
		return Me{}, errs.New(errs.RateLimited, "too many photo uploads in an hour")
	}
	key := photo.Key(userID)
	if err := a.Photos.Put(ctx, key, photo.ContentType, photo.Body); err != nil {
		return Me{}, errs.WrapCode(err, errs.Unavailable, contract.StorageUnavailable, "store photo")
	}
	return a.changeProfile(ctx, userID, func(q *store.Queries) (int64, error) {
		return q.SetPhotoKey(ctx, store.SetPhotoKeyParams{
			ID: userID, PhotoKey: pgtype.Text{String: key, Valid: true},
		})
	})
}

func (a App) changeProfile(
	ctx context.Context, userID uuid.UUID, change func(q *store.Queries) (int64, error),
) (Me, error) {
	var me Me
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		changed, err := change(store.New(tx))
		if err != nil {
			return errs.Wrap(err, "change profile")
		}
		if changed == 0 {
			return accountDeleted()
		}
		if err := emit(
			ctx,
			tx,
			userID,
			events.ByUser(userID),
			contract.UserProfileUpdated{UserID: userID},
		); err != nil {
			return err
		}
		me, err = a.me(ctx, tx, userID)
		return err
	})
	return me, err
}
