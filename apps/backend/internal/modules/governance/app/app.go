package app

import (
	"context"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type App struct {
	UoW     *db.UnitOfWork
	Users   identity.Users
	Cabals  cabal.Cabals
	Members cabal.Members
	Assets  market.Assets
	Prices  market.Prices
	Quotes  trading.Quotes
	Swaps   trading.Swaps
	Pots    treasury.Pots
	USDC    string
	Now     func() time.Time
}

func (a App) requireActive(ctx context.Context, q db.Querier, userID uuid.UUID) error {
	standing, err := a.Users.Standing(ctx, q, userID)
	if err != nil {
		return err
	}
	if standing != identity.Active {
		return errs.New(errs.Unauthorized, "a banned person cannot propose or vote")
	}
	return nil
}

func (a App) requireMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) error {
	isMember, err := a.Members.IsMember(ctx, q, cabalID, userID)
	if err != nil {
		return err
	}
	if !isMember {
		return errs.NewCode(errs.Forbidden, cabal.NotCabalMember, "only a member of the cabal may do this")
	}
	return nil
}

type lockedProposal struct {
	contract.Proposal
	isPastExpiry bool
}

func (p lockedProposal) requireOpen() error {
	if p.Status != contract.Open || p.isPastExpiry {
		return proposalClosed()
	}
	return nil
}

func lockProposal(ctx context.Context, tx *db.Tx, id uuid.UUID) (lockedProposal, error) {
	row, err := store.New(tx).LockProposal(ctx, id)
	if err != nil {
		return lockedProposal{}, proposalError(err, "lock proposal")
	}
	proposal, err := toProposal(row.Proposal)
	return lockedProposal{proposal, row.IsPastExpiry}, err
}

func closeOpen(
	ctx context.Context, tx *db.Tx, p contract.Proposal, to contract.Status, actor events.Actor, payload events.Payload,
) error {
	closed, err := store.New(tx).CloseProposal(ctx, store.CloseProposalParams{
		ID: p.ID, ToStatus: store.ProposalStatus(to),
	})
	if err != nil {
		return errs.Wrap(err, "close proposal")
	}
	if closed == 0 {
		return proposalClosed()
	}
	return emit(ctx, tx, p.ID, actor, payload)
}

func emit(ctx context.Context, tx *db.Tx, proposalID uuid.UUID, actor events.Actor, payload events.Payload) error {
	event, err := events.New(proposalID.String(), actor, payload)
	if err != nil {
		return err
	}
	_, err = tx.Emit(ctx, event)
	return err
}

func toProposal(row store.Proposal) (contract.Proposal, error) {
	amount, err := row.Amount.Int64Value()
	if err != nil {
		return contract.Proposal{}, errs.Wrap(err, "read proposal amount")
	}
	quoteOut, err := row.QuoteOutAmount.Int64Value()
	if err != nil {
		return contract.Proposal{}, errs.Wrap(err, "read quote amount")
	}
	return contract.Proposal{
		ID: row.ID, CabalID: row.CabalID, ProposerID: row.ProposerID, Side: contract.Side(row.Side),
		AssetID: row.AssetID, Amount: amount.Int64, QuoteOutAmount: quoteOut.Int64, QuotedAt: row.QuotedAt,
		ThresholdVotes: row.ThresholdVotes, VoterCount: row.VoterCount, SlippageBps: row.SlippageBps,
		MaxTradeBps: row.MaxTradeBps, Status: contract.Status(row.Status), ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}, nil
}

func numeric(amount int64) pgtype.Numeric {
	return pgtype.Numeric{Int: big.NewInt(amount), Valid: true}
}

func proposalError(err error, msg string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewCode(errs.NotFound, contract.ProposalNotFound, "no such proposal")
	}
	return errs.Wrap(err, msg)
}

func proposalClosed() error {
	return errs.NewCode(errs.Conflict, contract.ProposalClosed, "the proposal is closed")
}
