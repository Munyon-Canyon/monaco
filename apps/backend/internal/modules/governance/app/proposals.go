package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Proposals struct{}

func (Proposals) Proposal(ctx context.Context, q db.Querier, id uuid.UUID) (contract.Proposal, error) {
	row, err := store.New(q).GetProposal(ctx, id)
	if err != nil {
		return contract.Proposal{}, proposalError(err, "read proposal")
	}
	return toProposal(row)
}

func (p Proposals) ForExecution(ctx context.Context, tx *db.Tx, id uuid.UUID) (contract.Proposal, error) {
	proposal, err := p.Proposal(ctx, tx, id)
	if err != nil {
		return contract.Proposal{}, err
	}
	if !tx.Holds(db.CabalLock, proposal.CabalID) {
		return contract.Proposal{}, errs.New(errs.Internal, "lock the cabal before reading a proposal to execute")
	}
	return proposal, nil
}

func (p Proposals) Card(ctx context.Context, q db.Querier, id, viewer uuid.UUID) (contract.Card, error) {
	proposal, err := p.Proposal(ctx, q, id)
	if err != nil {
		return contract.Card{}, err
	}
	tally, err := store.New(q).TallyBallots(ctx, id)
	if err != nil {
		return contract.Card{}, errs.Wrap(err, "count ballots")
	}
	card := contract.Card{
		Status: proposal.Status, VotedCount: tally.YesVotes + tally.NoVotes,
		VoterCount: proposal.VoterCount, ThresholdVotes: proposal.ThresholdVotes,
	}
	ballot, err := store.New(q).GetBallot(ctx, store.GetBallotParams{ProposalID: id, VoterID: viewer})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return contract.Card{}, errs.Wrap(err, "read the viewer's ballot")
	}
	if ballot.Choice.Valid {
		choice := contract.Choice(ballot.Choice.VoteChoice)
		card.MyChoice = &choice
	}
	if ballot.Choice.Valid || proposal.Status != contract.Open {
		card.Totals = &contract.Totals{Yes: tally.YesVotes, No: tally.NoVotes}
	}
	return card, nil
}

func (Proposals) OpenFor(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]contract.Proposal, error) {
	rows, err := store.New(q).ListOpenProposals(ctx, cabalID)
	if err != nil {
		return nil, errs.Wrap(err, "list open proposals")
	}
	proposals := make([]contract.Proposal, 0, len(rows))
	for _, row := range rows {
		proposal, err := toProposal(row)
		if err != nil {
			return nil, err
		}
		proposals = append(proposals, proposal)
	}
	return proposals, nil
}

func (Proposals) UncastVoters(ctx context.Context, q db.Querier, id uuid.UUID) ([]uuid.UUID, error) {
	voters, err := store.New(q).ListUncastVoters(ctx, id)
	return voters, errs.Wrap(err, "list uncast voters")
}
