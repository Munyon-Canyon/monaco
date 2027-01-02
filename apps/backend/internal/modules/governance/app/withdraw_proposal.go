package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) WithdrawProposal(ctx context.Context, proposalID, userID uuid.UUID) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		proposal, err := lockProposal(ctx, tx, proposalID)
		if err != nil {
			return err
		}
		if proposal.ProposerID != userID {
			return errs.NewCode(errs.Forbidden, contract.NotProposer, "only the proposer may withdraw")
		}
		if proposal.Status == contract.Withdrawn {
			return nil
		}
		if err := proposal.requireOpen(); err != nil {
			return err
		}
		hasOthers, err := store.New(tx).HasVoteFromOthers(ctx, store.HasVoteFromOthersParams{
			ProposalID: proposalID, ProposerID: userID,
		})
		if err != nil {
			return errs.Wrap(err, "look for other votes")
		}
		if hasOthers {
			return errs.NewCode(errs.Conflict, contract.WithdrawNotAllowed, "someone else has voted")
		}
		return closeOpen(ctx, tx, proposal.Proposal, contract.Withdrawn, events.ByUser(userID),
			contract.ProposalWithdrawn{ProposalID: proposal.ID, CabalID: proposal.CabalID})
	})
}
