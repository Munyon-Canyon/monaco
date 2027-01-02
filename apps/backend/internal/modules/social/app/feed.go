package app

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/social/store"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Post struct {
	ID         uuid.UUID       `json:"id"`
	Kind       string          `json:"kind"`
	RefID      uuid.UUID       `json:"ref_id"`
	Actor      *person         `json:"actor"`
	Cabal      *postCabal      `json:"cabal"`
	AssetID    *uuid.UUID      `json:"asset_id"`
	Proposal   *ProposalCard   `json:"proposal"`
	Trade      *TradeCard      `json:"trade"`
	PriceMove  json.RawMessage `json:"price_move"`
	ReplyCount int64           `json:"reply_count"`
	Reactions  []Reaction      `json:"reactions"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type postCabal struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PictureURL *string   `json:"picture_url"`
}

type Feed struct {
	Posts      []Post  `json:"posts"`
	NextCursor *string `json:"next_cursor"`
}

type feedParts struct {
	people    map[uuid.UUID]*person
	cabals    map[uuid.UUID]cabal.Cabal
	proposals map[uuid.UUID]ProposalCard
	trades    map[uuid.UUID]trading.Card
	reactions map[uuid.UUID][]Reaction
	replies   map[uuid.UUID]int64
}

func (a App) ReadFeed(ctx context.Context, viewerID uuid.UUID, isFollowingOnly bool, page domain.Page) (Feed, error) {
	hidden, err := a.hiddenFrom(ctx, a.UoW, viewerID)
	if err != nil {
		return Feed{}, err
	}
	rows, err := store.New(a.UoW).ListFeed(ctx, store.ListFeedParams{
		ViewerID: viewerID, OnlyFollowing: isFollowingOnly, HiddenUserIds: hidden,
		BeforeCreatedAt: page.From.At, BeforeID: page.From.ID, MaxRows: page.Limit + 1,
	})
	if err != nil {
		return Feed{}, errs.Wrap(err, "list feed")
	}
	rows, next := cut(rows, page.Limit, func(f store.FeedItem) domain.Cursor {
		return domain.Cursor{At: f.CreatedAt, ID: f.ID}
	})
	parts, err := a.feedParts(ctx, viewerID, hidden, rows)
	if err != nil {
		return Feed{}, err
	}
	feed := Feed{Posts: make([]Post, 0, len(rows)), NextCursor: next}
	for _, row := range rows {
		if !row.CabalID.Valid || !isBanned(parts.cabals[row.CabalID.Bytes]) {
			feed.Posts = append(feed.Posts, parts.post(row))
		}
	}
	return feed, nil
}

func (a App) feedParts(
	ctx context.Context, viewerID uuid.UUID, hidden []uuid.UUID, rows []store.FeedItem,
) (parts feedParts, err error) {
	items := make([]uuid.UUID, 0, len(rows))
	var actors, cabals, proposals, swaps []uuid.UUID
	for _, row := range rows {
		items = append(items, row.ID)
		if row.ActorID.Valid {
			actors = append(actors, row.ActorID.Bytes)
		}
		if row.CabalID.Valid {
			cabals = append(cabals, row.CabalID.Bytes)
		}
		if row.RefKind == store.FeedRefKindProposal {
			proposals = append(proposals, row.RefID)
		}
		if row.RefKind == store.FeedRefKindSwap {
			swaps = append(swaps, row.RefID)
		}
	}
	if parts.people, err = a.people(ctx, a.UoW, actors); err != nil {
		return parts, err
	}
	if parts.cabals, err = a.Cabals.Cabals(ctx, a.UoW, cabals); err != nil {
		return parts, errs.Wrap(err, "read cabals")
	}
	if parts.proposals, err = a.proposalCards(ctx, viewerID, proposals); err != nil {
		return parts, err
	}
	if parts.trades, err = a.Trades.Cards(ctx, a.UoW, swaps); err != nil {
		return parts, errs.Wrap(err, "read trade cards")
	}
	if parts.reactions, err = itemReactions(ctx, a.UoW, viewerID, items); err != nil {
		return parts, err
	}
	replies, err := store.New(a.UoW).CountReplies(ctx, store.CountRepliesParams{
		FeedItemIds: items, HiddenUserIds: hidden,
	})
	parts.replies = make(map[uuid.UUID]int64, len(replies))
	for _, row := range replies {
		parts.replies[row.ThreadID] = row.Total
	}
	return parts, errs.Wrap(err, "count replies")
}

func (a App) proposalCards(
	ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID,
) (map[uuid.UUID]ProposalCard, error) {
	cards := make(map[uuid.UUID]ProposalCard, len(ids))
	for _, id := range ids {
		proposal, err := a.Proposals.Proposal(ctx, a.UoW, id)
		if err != nil {
			return nil, errs.Wrap(err, "read proposal")
		}
		tally, err := a.Proposals.Card(ctx, a.UoW, id, viewerID)
		if err != nil {
			return nil, errs.Wrap(err, "read proposal card")
		}
		card := ProposalCard{
			Status: string(tally.Status), Side: string(proposal.Side), Amount: strconv.FormatInt(proposal.Amount, 10),
			VotesCast: tally.VotedCount, VoterCount: tally.VoterCount,
		}
		if tally.Totals != nil {
			card.Yes, card.No = &tally.Totals.Yes, &tally.Totals.No
		}
		cards[id] = card
	}
	return cards, nil
}

func (p feedParts) post(row store.FeedItem) Post {
	post := Post{
		ID: row.ID, Kind: string(row.Kind), RefID: row.RefID, Actor: p.people[row.ActorID.Bytes],
		AssetID: idOrNil(row.AssetID), ReplyCount: p.replies[row.ID],
		Reactions: append([]Reaction{}, p.reactions[row.ID]...), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if c, isFound := p.cabals[row.CabalID.Bytes]; isFound {
		post.Cabal = &postCabal{ID: c.ID, Name: c.Name, PictureURL: textOrNil(c.PictureURL)}
	}
	if card, isFound := p.proposals[row.RefID]; isFound {
		post.Proposal = &card
	}
	if card, isFound := p.trades[row.RefID]; isFound {
		post.Trade = &TradeCard{
			Side: string(card.Side), AmountIn: card.Spent.String(), AmountOut: card.Received.String(),
		}
	}
	if row.Kind == store.FeedItemKindPriceMove {
		post.PriceMove = row.Payload
	}
	return post
}
