package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type VoidOrder struct {
	AdminID    uuid.UUID
	ProposalID uuid.UUID
	Reason     string
}

func (a App) VoidProposal(ctx context.Context, order VoidOrder) error {
	isAdmin, err := a.Users.IsAdmin(ctx, a.UoW, order.AdminID)
	if err != nil {
		return err
	}
	if !isAdmin {
		return errs.NewCode(errs.Forbidden, identity.AdminForbidden, "only an admin may do this")
	}
	reason := strings.TrimSpace(order.Reason)
	if reason == "" {
		return errs.NewCode(errs.InvalidInput, identity.ReasonRequired, "an admin action needs a reason")
	}
	seen, err := Proposals{}.Proposal(ctx, a.UoW, order.ProposalID)
	if err != nil {
		return err
	}
	admin := events.ByAdmin(order.AdminID)
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Pots.LockCabal(ctx, tx, seen.CabalID); err != nil {
			return err
		}
		proposal, err := lockProposal(ctx, tx, order.ProposalID)
		if err != nil {
			return err
		}
		if err := a.void(ctx, tx, proposal.Proposal, admin); err != nil {
			return err
		}
		before, err := json.Marshal(map[string]contract.Status{"status": proposal.Status})
		if err != nil {
			return errs.Wrap(err, "encode the status before the void")
		}
		return emit(ctx, tx, proposal.ID, admin, events.AdminAction{
			Action: "proposal_void", TargetType: "proposal", TargetID: proposal.ID.String(), Reason: reason,
			Before: before, After: json.RawMessage(`{"status":"voided"}`),
		})
	})
}

func (a App) void(ctx context.Context, tx *db.Tx, p contract.Proposal, admin events.Actor) error {
	voided := contract.ProposalVoided{ProposalID: p.ID, CabalID: p.CabalID}
	if p.Status != contract.Passed {
		return closeOpen(ctx, tx, p, contract.Voided, admin, voided)
	}
	isLive, err := a.Swaps.HasLiveSwapFor(ctx, tx, p.ID)
	if err != nil {
		return err
	}
	if isLive {
		return errs.NewCode(errs.Conflict, contract.LiveSwapExists, "the proposal has a swap in flight")
	}
	if err := moveClosed(ctx, tx, p, contract.Voided); err != nil {
		return err
	}
	return emit(ctx, tx, p.ID, admin, voided)
}

func moveClosed(ctx context.Context, tx *db.Tx, p contract.Proposal, to contract.Status) error {
	moved, err := store.New(tx).MoveClosedProposal(ctx, store.MoveClosedProposalParams{
		ID: p.ID, FromStatus: store.ProposalStatus(p.Status), ToStatus: store.ProposalStatus(to),
	})
	if err != nil {
		return errs.Wrap(err, "move proposal")
	}
	if moved == 0 {
		return proposalClosed()
	}
	return nil
}
