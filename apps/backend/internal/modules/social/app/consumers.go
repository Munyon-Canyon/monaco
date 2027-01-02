package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type Consumer struct {
	Name      string
	EventType string
	Handle    func(ctx context.Context, tx *db.Tx, event events.Envelope) error
}

type cabalCreated struct {
	CabalID   uuid.UUID `json:"cabal_id"`
	CreatorID uuid.UUID `json:"creator_id"`
}

type memberChanged struct {
	CabalID uuid.UUID `json:"cabal_id"`
	UserID  uuid.UUID `json:"user_id"`
}

type cabalBanned struct {
	CabalID uuid.UUID `json:"cabal_id"`
}

type proposalCreated struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	ProposerID uuid.UUID `json:"proposer_id"`
	AssetID    uuid.UUID `json:"asset_id"`
}

type proposalMoved struct {
	ProposalID uuid.UUID `json:"proposal_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
}

type tradeSettled struct {
	OpID       uuid.UUID `json:"op_id"`
	CabalID    uuid.UUID `json:"cabal_id"`
	ProposalID uuid.UUID `json:"proposal_id"`
	AssetID    uuid.UUID `json:"asset_id"`
}

func (a App) Consumers() []Consumer {
	return []Consumer{
		on("social.feed", "cabal.created", a.postCabalCreated),
		on("social.feed.joined", "cabal.member_joined", a.postMemberJoined),
		on("social.feed.cabal_banned", "cabal.banned", a.hideCabal),
		on("social.feed.proposal_created", "proposal.created", a.postProposal),
		on("social.feed.vote_cast", "vote.cast", a.bumpProposal),
		on("social.feed.proposal_passed", "proposal.passed", a.bumpProposal),
		on("social.feed.proposal_failed", "proposal.failed", a.bumpProposal),
		on("social.feed.proposal_expired", "proposal.expired", a.bumpProposal),
		on("social.feed.proposal_withdrawn", "proposal.withdrawn", a.bumpProposal),
		on("social.feed.proposal_voided", "proposal.voided", a.bumpProposal),
		on("social.feed.proposal_executed", "proposal.executed", a.bumpProposal),
		on("social.feed.proposal_blocked", "proposal.execution_blocked", a.bumpProposal),
		on("social.feed.trade_confirmed", "trade.confirmed", a.postTrade),
		on("social.feed.trade_failed", "trade.failed", a.bumpTradedProposal),
		on("social.feed.price_moved", "asset.price_moved", a.postPriceMove),
		on("social.thread.proposal_failed", "proposal.failed", a.proposalReply(store.SystemOutcomeProposalFailed)),
		on("social.thread.proposal_expired", "proposal.expired", a.proposalReply(store.SystemOutcomeProposalExpired)),
		on("social.thread.trade_confirmed", "trade.confirmed", a.tradeReply(store.SystemOutcomeTradeConfirmed)),
		on("social.thread.trade_failed", "trade.failed", a.tradeReply(store.SystemOutcomeTradeFailed)),
		on("social.realtime", "chat.message_posted", a.publishChatMessage),
		on("social.realtime_revoke.left", "cabal.member_left", a.revokeMember),
		on("social.realtime_revoke.deleted", "user.deleted", a.revokeDeleted),
		on("social.report_alert", "report.created", a.alertReport),
	}
}

type handler[T any] func(ctx context.Context, tx *db.Tx, event events.Envelope, payload T) error

func on[T any](name, eventType string, handle handler[T]) Consumer {
	return Consumer{Name: name, EventType: eventType, Handle: func(
		ctx context.Context, tx *db.Tx, event events.Envelope,
	) error {
		if event.Type != eventType || event.Version != 1 {
			return errs.New(errs.InvalidInput, name+" got "+event.Type+" of an unknown type or version")
		}
		var payload T
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			return errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "decode "+eventType)
		}
		return handle(ctx, tx, event, payload)
	}}
}

func (a App) postCabalCreated(ctx context.Context, tx *db.Tx, _ events.Envelope, e cabalCreated) error {
	_, err := a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindCabalCreated, RefKind: store.FeedRefKindCabal, RefID: e.CabalID,
		CabalID: orNull(e.CabalID), ActorID: orNull(e.CreatorID),
	}, e.CabalID, e.CreatorID)
	return err
}

func (a App) postMemberJoined(ctx context.Context, tx *db.Tx, event events.Envelope, e memberChanged) error {
	_, err := a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindMemberJoined, RefKind: store.FeedRefKindMembership, RefID: event.ID,
		CabalID: orNull(e.CabalID), ActorID: orNull(e.UserID),
	}, e.CabalID, e.UserID)
	return err
}

func (a App) postPriceMove(ctx context.Context, tx *db.Tx, event events.Envelope, e market.AssetPriceMoved) error {
	payload, err := json.Marshal(map[string]any{"direction": e.Direction, "change_bps": e.ChangeBps})
	if err != nil {
		return errs.Wrap(err, "encode price move")
	}
	_, err = a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindPriceMove, RefKind: store.FeedRefKindPriceMove, RefID: event.ID,
		AssetID: orNull(e.AssetID), Payload: payload,
	}, e.AssetID)
	return err
}

func (a App) postProposal(ctx context.Context, tx *db.Tx, _ events.Envelope, e proposalCreated) error {
	_, err := a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindProposal, RefKind: store.FeedRefKindProposal, RefID: e.ProposalID,
		CabalID: orNull(e.CabalID), ActorID: orNull(e.ProposerID), AssetID: orNull(e.AssetID),
	}, e.ProposalID, e.CabalID, e.ProposerID, e.AssetID)
	return err
}

func (a App) bumpProposal(ctx context.Context, tx *db.Tx, _ events.Envelope, e proposalMoved) error {
	_, err := a.proposalPost(ctx, tx, e)
	return err
}

func (a App) proposalPost(ctx context.Context, tx *db.Tx, e proposalMoved) (store.UpsertFeedItemRow, error) {
	return a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindProposal, RefKind: store.FeedRefKindProposal, RefID: e.ProposalID,
		CabalID: orNull(e.CabalID),
	}, e.ProposalID, e.CabalID)
}

func (a App) postTrade(ctx context.Context, tx *db.Tx, _ events.Envelope, e tradeSettled) error {
	if e.ProposalID == uuid.Nil {
		return nil
	}
	proposal, err := a.proposalPost(ctx, tx, proposalMoved{ProposalID: e.ProposalID, CabalID: e.CabalID})
	if err != nil {
		return err
	}
	if !proposal.ActorID.Valid {
		return errs.New(errs.Unavailable, "proposal.created has not arrived, so the trade has no proposer yet")
	}
	_, err = a.post(ctx, tx, store.UpsertFeedItemParams{
		Kind: store.FeedItemKindTrade, RefKind: store.FeedRefKindSwap, RefID: e.OpID,
		CabalID: orNull(e.CabalID), ActorID: proposal.ActorID, AssetID: orNull(e.AssetID),
	}, e.OpID, e.CabalID, e.AssetID)
	return err
}

func (a App) bumpTradedProposal(ctx context.Context, tx *db.Tx, event events.Envelope, e tradeSettled) error {
	if e.ProposalID == uuid.Nil {
		return nil
	}
	return a.bumpProposal(ctx, tx, event, proposalMoved{ProposalID: e.ProposalID, CabalID: e.CabalID})
}

func (a App) proposalReply(outcome store.SystemOutcome) handler[proposalMoved] {
	return func(ctx context.Context, tx *db.Tx, _ events.Envelope, e proposalMoved) error {
		proposal, err := a.proposalPost(ctx, tx, e)
		if err != nil {
			return err
		}
		_, err = store.New(tx).InsertSystemReply(ctx, store.InsertSystemReplyParams{
			CabalID: e.CabalID, FeedItemID: proposal.ID, SystemOutcome: outcome,
		})
		return errs.Wrap(err, "insert system reply")
	}
}

func (a App) tradeReply(outcome store.SystemOutcome) handler[tradeSettled] {
	return func(ctx context.Context, tx *db.Tx, event events.Envelope, e tradeSettled) error {
		if e.ProposalID == uuid.Nil {
			return nil
		}
		moved := proposalMoved{ProposalID: e.ProposalID, CabalID: e.CabalID}
		return a.proposalReply(outcome)(ctx, tx, event, moved)
	}
}

func (a App) post(
	ctx context.Context, tx *db.Tx, item store.UpsertFeedItemParams, required ...uuid.UUID,
) (store.UpsertFeedItemRow, error) {
	if slices.Contains(required, uuid.Nil) {
		return store.UpsertFeedItemRow{}, errs.New(errs.InvalidInput, "the event misses an id the post needs")
	}
	if item.CabalID.Valid {
		cabals, err := a.Cabals.Cabals(ctx, tx, []uuid.UUID{item.CabalID.Bytes})
		if err != nil {
			return store.UpsertFeedItemRow{}, errs.Wrap(err, "read cabal")
		}
		item.IsHidden = cabals[item.CabalID.Bytes].IsBanned
	}
	if item.Payload == nil {
		item.Payload = []byte(`{}`)
	}
	row, err := store.New(tx).UpsertFeedItem(ctx, item)
	return row, errs.Wrap(err, "write post")
}

func (a App) hideCabal(ctx context.Context, tx *db.Tx, _ events.Envelope, e cabalBanned) error {
	_, err := store.New(tx).HideCabalFeedItems(ctx, e.CabalID)
	return errs.Wrap(err, "hide the posts of a banned cabal")
}

func (a App) publishChatMessage(
	ctx context.Context, tx *db.Tx, _ events.Envelope, e contract.ChatMessagePosted,
) error {
	message, err := liveComment(ctx, tx, e.MessageID, contract.ChatMessageNotFound)
	if errs.CodeOf(err) == contract.ChatMessageNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	body, err := a.encodeComment(ctx, tx, message)
	if err != nil {
		return err
	}
	return errs.Wrap(a.Realtime.Publish(ctx, channelOf(e.CabalID), e.MessageID.String(), body), "publish message")
}

func (a App) revokeMember(ctx context.Context, _ *db.Tx, _ events.Envelope, e memberChanged) error {
	return errs.Wrap(a.Realtime.Revoke(ctx, e.UserID), "revoke live chat")
}

func (a App) revokeDeleted(ctx context.Context, _ *db.Tx, _ events.Envelope, e identity.UserDeleted) error {
	return errs.Wrap(a.Realtime.Revoke(ctx, e.UserID), "revoke live chat")
}

func (a App) alertReport(ctx context.Context, tx *db.Tx, _ events.Envelope, e contract.ReportCreated) error {
	a.Log.WarnContext(ctx, "content reported",
		slog.String("report_id", e.ReportID.String()), slog.String("target_type", e.TargetType),
		slog.String("target_id", e.TargetID.String()), slog.String("reason", e.Reason))
	return a.gaugeOpenReports(ctx, tx)
}
