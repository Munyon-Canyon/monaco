package app

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type App struct {
	UoW       *db.UnitOfWork
	Users     identity.Users
	Blocks    identity.Blocks
	Cabals    Cabals
	Members   Members
	Proposals Proposals
	Trades    Trades
	Realtime  Realtime
	Reports   ReportGauge
	Limits    *Limits
	Log       *slog.Logger
}

type person struct {
	ID          uuid.UUID `json:"id"`
	Handle      *string   `json:"handle"`
	DisplayName string    `json:"display_name"`
	PhotoURL    *string   `json:"photo_url"`
}

func (a App) people(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]*person, error) {
	profiles, err := a.Users.Profiles(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	people := make(map[uuid.UUID]*person, len(profiles))
	for id, p := range profiles {
		people[id] = &person{
			ID: id, Handle: textOrNil(p.Handle), DisplayName: p.DisplayName, PhotoURL: textOrNil(p.PhotoURL),
		}
	}
	return people, nil
}

func (a App) hiddenFrom(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := a.Blocks.BlockedEither(ctx, q, userID)
	return append([]uuid.UUID{}, ids...), err
}

func (a App) requireUnbanned(ctx context.Context, q db.Querier, userID uuid.UUID) error {
	standing, err := a.Users.Standing(ctx, q, userID)
	if err != nil {
		return err
	}
	if standing != identity.Active {
		return errs.NewCode(errs.Forbidden, errs.Unauthorized, "a banned person cannot post")
	}
	return nil
}

func (a App) requireExists(ctx context.Context, q db.Querier, userID uuid.UUID) (identity.Standing, error) {
	standing, err := a.Users.Standing(ctx, q, userID)
	if err == nil && standing == identity.Deleted {
		err = errs.NewCode(errs.NotFound, identity.UserNotFound, "the person deleted their account")
	}
	return standing, err
}

func (a App) mentionable(
	ctx context.Context, q db.Querier, cabalID uuid.UUID, asked, hidden []uuid.UUID,
) ([]uuid.UUID, error) {
	mentioned := []uuid.UUID{}
	if len(asked) == 0 {
		return mentioned, nil
	}
	profiles, err := a.Users.Profiles(ctx, q, asked)
	if err != nil {
		return nil, err
	}
	var members []uuid.UUID
	if cabalID != uuid.Nil {
		if members, err = a.Members.Members(ctx, q, cabalID); err != nil {
			return nil, err
		}
	}
	for _, id := range asked {
		isReachable := profiles[id].Standing == identity.Active && !slices.Contains(hidden, id) &&
			(cabalID == uuid.Nil || slices.Contains(members, id))
		if isReachable && !slices.Contains(mentioned, id) {
			mentioned = append(mentioned, id)
		}
	}
	return mentioned, nil
}

func emit(ctx context.Context, tx *db.Tx, subject uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(subject.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func orNull(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

func idOrNil(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	value := uuid.UUID(id.Bytes)
	return &value
}

func textOrNil(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func notCabalMember() error {
	return errs.NewCode(errs.Forbidden, contract.NotCabalMember, "only members may use this chat")
}
