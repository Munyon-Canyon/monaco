package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const expireBatch = 100

type NamedVote struct {
	UserID      uuid.UUID
	Handle      string
	DisplayName string
	PhotoURL    string
	Choice      contract.Choice
}

type Votes struct {
	Card  contract.Card
	Names []NamedVote
}

func (a App) CastVote(ctx context.Context, proposalID, voterID uuid.UUID, choice contract.Choice) (Votes, error) {
	if choice != contract.Yes && choice != contract.No {
		return Votes{}, errs.New(errs.InvalidInput, "a vote is yes or no")
	}
	var votes Votes
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		proposal, err := lockProposal(ctx, tx, proposalID)
		if err != nil {
			return err
		}
		if err := a.requireActive(ctx, tx, voterID); err != nil {
			return err
		}
		if err := a.requireMember(ctx, tx, proposal.CabalID, voterID); err != nil {
			return err
		}
		if err := castBallot(ctx, tx, proposal, voterID, choice); err != nil {
			return err
		}
		votes, err = a.votesSeenBy(ctx, tx, proposalID, voterID)
		return err
	})
	return votes, err
}

func castBallot(
	ctx context.Context, tx *db.Tx, proposal lockedProposal, voterID uuid.UUID, choice contract.Choice,
) error {
	q := store.New(tx)
	ballot, err := q.GetBallot(ctx, store.GetBallotParams{ProposalID: proposal.ID, VoterID: voterID})
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.NewCode(errs.Forbidden, contract.NotAVoter, "the person is not one of the proposal's voters")
	}
	if err != nil {
		return errs.Wrap(err, "read ballot")
	}
	if ballot.Choice.Valid {
		return nil
	}
	if err := proposal.requireOpen(); err != nil {
		return err
	}
	if _, err := q.CastBallot(ctx, store.CastBallotParams{
		ProposalID: proposal.ID, VoterID: voterID, Choice: store.VoteChoice(choice),
	}); err != nil {
		return errs.Wrap(err, "cast ballot")
	}
	voter := events.ByUser(voterID)
	if err := emit(ctx, tx, proposal.ID, voter, contract.VoteCast{
		ProposalID: proposal.ID, CabalID: proposal.CabalID, VoterID: voterID,
	}); err != nil {
		return err
	}
	_, err = closeIfDecided(ctx, tx, proposal.Proposal, voter)
	return err
}

func closeIfDecided(
	ctx context.Context, tx *db.Tx, p contract.Proposal, actor events.Actor,
) (contract.Status, error) {
	tally, err := store.New(tx).TallyBallots(ctx, p.ID)
	if err != nil {
		return "", errs.Wrap(err, "count ballots")
	}
	verdict := domain.Verdict(tally.YesVotes, tally.Uncast, p.ThresholdVotes)
	if verdict == contract.Open {
		return verdict, nil
	}
	var closed events.Payload = contract.ProposalFailed{ProposalID: p.ID, CabalID: p.CabalID}
	if verdict == contract.Passed {
		closed = contract.ProposalPassed{
			ProposalID: p.ID, CabalID: p.CabalID, Side: p.Side, AssetID: p.AssetID, Amount: p.Amount,
			QuoteOutAmount: p.QuoteOutAmount, QuotedAt: p.QuotedAt,
			SlippageBps: p.SlippageBps, MaxTradeBps: p.MaxTradeBps,
		}
	}
	return verdict, closeOpen(ctx, tx, p, verdict, actor, closed)
}

func (a App) ListVotes(ctx context.Context, proposalID, viewerID uuid.UUID) (Votes, error) {
	proposal, err := Proposals{}.Proposal(ctx, a.UoW, proposalID)
	if err != nil {
		return Votes{}, err
	}
	if err := a.requireMember(ctx, a.UoW, proposal.CabalID, viewerID); err != nil {
		return Votes{}, err
	}
	return a.votesSeenBy(ctx, a.UoW, proposalID, viewerID)
}

func (a App) votesSeenBy(ctx context.Context, q db.Querier, proposalID, viewerID uuid.UUID) (Votes, error) {
	card, err := Proposals{}.Card(ctx, q, proposalID, viewerID)
	if err != nil || card.Status == contract.Open {
		return Votes{Card: card}, err
	}
	ballots, err := store.New(q).ListBallots(ctx, proposalID)
	if err != nil {
		return Votes{}, errs.Wrap(err, "list ballots")
	}
	ids := make([]uuid.UUID, 0, len(ballots))
	for _, ballot := range ballots {
		ids = append(ids, ballot.VoterID)
	}
	profiles, err := a.Users.Profiles(ctx, q, ids)
	if err != nil {
		return Votes{}, err
	}
	names := make([]NamedVote, 0, len(ballots))
	for _, ballot := range ballots {
		if !ballot.Choice.Valid {
			continue
		}
		profile := profiles[ballot.VoterID]
		names = append(names, NamedVote{
			UserID: ballot.VoterID, Handle: profile.Handle, DisplayName: profile.DisplayName,
			PhotoURL: profile.PhotoURL, Choice: contract.Choice(ballot.Choice.VoteChoice),
		})
	}
	return Votes{Card: card, Names: names}, nil
}

func (a App) ExpireProposals(ctx context.Context) error {
	for {
		expired := 0
		err := a.UoW.Do(ctx, func(tx *db.Tx) error {
			rows, err := store.New(tx).ExpireProposals(ctx, expireBatch)
			if err != nil {
				return errs.Wrap(err, "expire proposals")
			}
			expired = len(rows)
			for _, row := range rows {
				if err := emit(ctx, tx, row.ID, events.BySystem(), contract.ProposalExpired{
					ProposalID: row.ID, CabalID: row.CabalID,
				}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || expired < expireBatch {
			return err
		}
	}
}
