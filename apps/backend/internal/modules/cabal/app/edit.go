package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) UpdateCabal(ctx context.Context, cabalID, userID uuid.UUID, edit domain.Edit) (contract.Cabal, error) {
	return a.change(ctx, cabalID, userID, func(tx *db.Tx) error {
		cabal, err := a.Reader().Cabal(ctx, tx, cabalID)
		if err != nil {
			return err
		}
		terms, err := edit.Apply(domain.Terms{Name: cabal.Name, Rules: cabal.Rules})
		if err != nil {
			return err
		}
		if cabal.Rules.VoterMode == contract.EveryoneVotes && terms.Rules.VoterMode == contract.ListedVoters {
			if err := store.New(tx).ListCurrentMembersAsVoters(ctx, cabalID); err != nil {
				return errs.Wrap(err, "list the current voters")
			}
		}
		_, err = store.New(tx).UpdateCabal(ctx, store.UpdateCabalParams{
			ID: cabalID, Name: terms.Name,
			JoinMode: store.JoinMode(terms.Rules.JoinMode), VoterMode: store.VoterMode(terms.Rules.VoterMode),
			Threshold:             store.VoteThreshold(terms.Rules.Threshold),
			ProposalExpirySeconds: terms.Rules.ProposalExpirySeconds,
			SlippageBps:           terms.Rules.SlippageBps, MaxTradeBps: terms.Rules.MaxTradeBps,
		})
		return errs.Wrap(err, "update cabal")
	})
}

func (a App) SetCabalPicture(
	ctx context.Context, cabalID, userID uuid.UUID, picture domain.Picture,
) (contract.Cabal, error) {
	if _, err := a.Reader().Cabal(ctx, a.UoW, cabalID); err != nil {
		return contract.Cabal{}, err
	}
	if err := requireCreator(ctx, a.UoW, cabalID, userID); err != nil {
		return contract.Cabal{}, err
	}
	key := picture.Key(cabalID)
	if err := a.Pictures.Put(ctx, key, picture.ContentType, picture.Body); err != nil {
		return contract.Cabal{}, errs.WrapCode(err, errs.Unavailable, identity.StorageUnavailable, "store picture")
	}
	return a.setPictureKey(ctx, cabalID, userID, pgtype.Text{String: key, Valid: true})
}

func (a App) RemoveCabalPicture(ctx context.Context, cabalID, userID uuid.UUID) (contract.Cabal, error) {
	return a.setPictureKey(ctx, cabalID, userID, pgtype.Text{})
}

func (a App) setPictureKey(
	ctx context.Context, cabalID, userID uuid.UUID, key pgtype.Text,
) (contract.Cabal, error) {
	return a.change(ctx, cabalID, userID, func(tx *db.Tx) error {
		_, err := store.New(tx).SetCabalPicture(ctx, store.SetCabalPictureParams{ID: cabalID, PictureKey: key})
		return errs.Wrap(err, "set picture")
	})
}

func (a App) change(
	ctx context.Context, cabalID, userID uuid.UUID, apply func(tx *db.Tx) error,
) (contract.Cabal, error) {
	var cabal contract.Cabal
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		if _, err := lockOwnCabal(ctx, tx, cabalID, userID); err != nil {
			return err
		}
		if err := apply(tx); err != nil {
			return err
		}
		if err := emit(ctx, tx, cabalID, events.ByUser(userID), contract.CabalUpdated{CabalID: cabalID}); err != nil {
			return err
		}
		var err error
		cabal, err = a.Reader().Cabal(ctx, tx, cabalID)
		return err
	})
	return cabal, err
}
