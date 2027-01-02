package app

import (
	"context"
	"crypto/rand"
	"math/big"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/cabal/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const (
	joinCodeLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	joinCodeLength  = 8
)

func (a App) CreateCabal(
	ctx context.Context, creatorID uuid.UUID, requestKey string, terms domain.Terms,
) (contract.Cabal, error) {
	if err := a.requireActive(ctx, a.UoW, creatorID); err != nil {
		return contract.Cabal{}, err
	}
	wallet, err := a.PotWallets.FindOrCreatePotWallet(ctx, creatorID.String()+":"+requestKey)
	if errs.ClassOf(err) == errs.Unavailable {
		return contract.Cabal{}, errs.WrapCode(err, errs.Unavailable, identity.PrivyUnavailable, "create pot wallet")
	}
	if err != nil {
		return contract.Cabal{}, errs.Wrap(err, "create pot wallet")
	}
	var cabal contract.Cabal
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.lockActivePerson(ctx, tx, creatorID); err != nil {
			return err
		}
		made, isMade, err := a.Wallets.ByAddress(ctx, tx, wallet.Address)
		if err != nil {
			return err
		}
		id := made.Owner.ID
		if !isMade {
			if id, err = a.insertCabal(ctx, tx, creatorID, terms, wallet); err != nil {
				return err
			}
		}
		cabal, err = a.Reader().Cabal(ctx, tx, id)
		return err
	})
	return cabal, err
}

func (a App) insertCabal(
	ctx context.Context, tx *db.Tx, creatorID uuid.UUID, terms domain.Terms, wallet auth.Wallet,
) (uuid.UUID, error) {
	code, err := newJoinCode()
	if err != nil {
		return uuid.Nil, err
	}
	q := store.New(tx)
	id, err := q.InsertCabal(ctx, store.InsertCabalParams{
		Name: terms.Name, CreatorID: creatorID, JoinCode: code,
		JoinMode: store.JoinMode(terms.Rules.JoinMode), VoterMode: store.VoterMode(terms.Rules.VoterMode),
		Threshold:             store.VoteThreshold(terms.Rules.Threshold),
		ProposalExpirySeconds: terms.Rules.ProposalExpirySeconds,
		SlippageBps:           terms.Rules.SlippageBps, MaxTradeBps: terms.Rules.MaxTradeBps,
	})
	if err != nil {
		return uuid.Nil, errs.Wrap(err, "insert cabal")
	}
	if _, err := q.UpsertMember(ctx, store.UpsertMemberParams{
		CabalID: id, UserID: creatorID, Role: store.MemberRoleCreator, Status: store.MemberStatusActive, CanVote: true,
	}); err != nil {
		return uuid.Nil, errs.Wrap(err, "insert creator")
	}
	if err := a.Wallets.AttachPotWallet(ctx, tx, id, wallet); err != nil {
		return uuid.Nil, err
	}
	return id, emit(ctx, tx, id, events.ByUser(creatorID), contract.CabalCreated{CabalID: id})
}

func newJoinCode() (string, error) {
	code := make([]byte, joinCodeLength)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(joinCodeLetters))))
		if err != nil {
			return "", errs.Wrap(err, "draw join code")
		}
		code[i] = joinCodeLetters[n.Int64()]
	}
	return string(code), nil
}
