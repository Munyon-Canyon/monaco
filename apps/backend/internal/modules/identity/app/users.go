package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/identity/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Users struct{ Photos PhotoStore }

func (u Users) Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]contract.Profile, error) {
	rows, err := store.New(q).ListUsers(ctx, ids)
	if err != nil {
		return nil, errs.Wrap(err, "list users")
	}
	profiles := make(map[uuid.UUID]contract.Profile, len(rows))
	for _, row := range rows {
		profiles[row.ID] = u.profile(store.GetUserByHandleRow(row))
	}
	return profiles, nil
}

func (u Users) ByHandle(ctx context.Context, q db.Querier, handle string) (contract.Profile, error) {
	row, err := store.New(q).GetUserByHandle(ctx, strings.ToLower(handle))
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Profile{}, userNotFound()
	}
	if err != nil {
		return contract.Profile{}, errs.Wrap(err, "find user by handle")
	}
	return u.profile(row), nil
}

func (u Users) Standing(ctx context.Context, q db.Querier, id uuid.UUID) (contract.Standing, error) {
	profiles, err := u.Profiles(ctx, q, []uuid.UUID{id})
	if err != nil {
		return "", err
	}
	profile, isFound := profiles[id]
	if !isFound {
		return "", userNotFound()
	}
	return profile.Standing, nil
}

func (Users) Unlisted(ctx context.Context, q db.Querier) ([]uuid.UUID, error) {
	ids, err := store.New(q).ListUnlistedUsers(ctx)
	return ids, errs.Wrap(err, "list banned and deleted users")
}

func (Users) IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (bool, error) {
	rows, err := store.New(q).ListUsers(ctx, []uuid.UUID{id})
	return len(rows) == 1 && rows[0].IsAdmin, errs.Wrap(err, "read admin flag")
}

func (Users) HasAdmin(ctx context.Context, q db.Querier) (bool, error) {
	hasAdmin, err := store.New(q).HasAdmin(ctx)
	return hasAdmin, errs.Wrap(err, "look for an admin")
}

func (Users) SetAdmin(ctx context.Context, tx *db.Tx, id uuid.UUID, isAdmin bool) error {
	changed, err := store.New(tx).SetAdmin(ctx, store.SetAdminParams{ID: id, IsAdmin: isAdmin})
	if err != nil {
		return errs.Wrap(err, "set admin flag")
	}
	if changed == 0 {
		return userNotFound()
	}
	return nil
}

func (Users) PushOff(
	ctx context.Context, q db.Querier, ids []uuid.UUID,
) (map[uuid.UUID][]contract.PushKind, error) {
	rows, err := store.New(q).ListPushOff(ctx, ids)
	if err != nil {
		return nil, errs.Wrap(err, "list push switches")
	}
	off := make(map[uuid.UUID][]contract.PushKind, len(rows))
	for _, row := range rows {
		for _, kind := range row.PushOff {
			off[row.ID] = append(off[row.ID], contract.PushKind(kind))
		}
	}
	return off, nil
}

func (Users) SetPushOff(ctx context.Context, tx *db.Tx, id uuid.UUID, off []contract.PushKind) error {
	kinds := make([]string, 0, len(off))
	for _, kind := range off {
		kinds = append(kinds, string(kind))
	}
	changed, err := store.New(tx).SetPushOff(ctx, store.SetPushOffParams{ID: id, Kinds: kinds})
	if err != nil {
		return errs.Wrap(err, "set push switches")
	}
	if changed == 0 {
		return userNotFound()
	}
	return nil
}

func (u Users) profile(row store.GetUserByHandleRow) contract.Profile {
	profile := contract.Profile{
		ID: row.ID, Handle: row.Handle.String, DisplayName: row.DisplayName, Standing: contract.Active,
	}
	if row.PhotoKey.Valid {
		profile.PhotoURL = u.Photos.URL(row.PhotoKey.String)
	}
	switch {
	case row.DeletedAt.Valid:
		profile.Standing = contract.Deleted
	case row.BannedAt.Valid:
		profile.Standing = contract.Banned
	}
	return profile
}

func userNotFound() error {
	return errs.NewCode(errs.NotFound, contract.UserNotFound, "no such person")
}
