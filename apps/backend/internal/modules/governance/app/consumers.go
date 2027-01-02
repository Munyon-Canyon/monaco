package app

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

func (a App) VoidProposalsOfBanned(ctx context.Context, tx *db.Tx, event events.Envelope) error {
	change, err := events.Decode[identity.UserAccountStatusChanged](event.Event)
	if err != nil || change.Standing != identity.Banned {
		return err
	}
	standing, err := a.Users.Standing(ctx, tx, change.UserID)
	if err != nil || standing != identity.Banned {
		return err
	}
	ids, err := store.New(tx).ListOpenProposalIDsByProposer(ctx, change.UserID)
	if err != nil {
		return errs.Wrap(err, "list open proposals of the banned person")
	}
	for _, id := range ids {
		proposal, err := lockProposal(ctx, tx, id)
		if err != nil {
			return err
		}
		if proposal.Status != contract.Open {
			continue
		}
		if err := closeOpen(ctx, tx, proposal.Proposal, contract.Voided, events.BySystem(),
			contract.ProposalVoided{ProposalID: id, CabalID: proposal.CabalID}); err != nil {
			return err
		}
	}
	return nil
}

func (a App) RecordTradeOutcome(ctx context.Context, tx *db.Tx, event events.Envelope) error {
	if event.Version != 1 {
		return errs.New(errs.InvalidInput, "unknown version of "+event.Type)
	}
	var trade struct {
		ProposalID uuid.UUID `json:"proposal_id"`
	}
	if err := json.Unmarshal(event.Payload, &trade); err != nil {
		return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "decode event "+event.Type)
	}
	if trade.ProposalID == uuid.Nil {
		return nil
	}
	proposal, err := lockProposal(ctx, tx, trade.ProposalID)
	if err != nil {
		return err
	}
	next := domain.AfterTrade(proposal.Status, domain.TradeEvent(event.Type))
	if next == proposal.Status {
		return nil
	}
	if next == contract.Passed || next == contract.ExecutionBlocked {
		isLive, err := a.Swaps.HasLiveSwapFor(ctx, tx, proposal.ID)
		if err != nil || isLive != (next == contract.Passed) {
			return err
		}
	}
	return moveClosed(ctx, tx, proposal.Proposal, next)
}
