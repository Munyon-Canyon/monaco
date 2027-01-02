package app

import (
	"context"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/domain"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/store"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const maxPriceAge = 5 * time.Minute

type Draft struct {
	RequestKey uuid.UUID
	CabalID    uuid.UUID
	ProposerID uuid.UUID
	Side       contract.Side
	AssetID    uuid.UUID
	Amount     int64
}

func (a App) ProposeTrade(ctx context.Context, draft Draft) (contract.Proposal, error) {
	if draft.Amount <= 0 || draft.Side != contract.Buy && draft.Side != contract.Sell {
		return contract.Proposal{}, errs.New(errs.InvalidInput, "a proposal buys or sells an amount above zero")
	}
	if err := a.requireActive(ctx, a.UoW, draft.ProposerID); err != nil {
		return contract.Proposal{}, err
	}
	if err := a.requireMember(ctx, a.UoW, draft.CabalID, draft.ProposerID); err != nil {
		return contract.Proposal{}, err
	}
	earlier, isRepeat, err := findByRequest(ctx, a.UoW, draft)
	if err != nil || isRepeat {
		return earlier, err
	}
	asset, err := a.tradableAsset(ctx, draft.AssetID)
	if err != nil {
		return contract.Proposal{}, err
	}
	value, err := a.markValue(ctx, draft, asset)
	if err != nil {
		return contract.Proposal{}, err
	}
	quote, err := a.Quotes.Quote(ctx, asset.Mint, trading.Side(draft.Side), big.NewInt(draft.Amount))
	if err != nil {
		return contract.Proposal{}, err
	}
	if quote.OutAmount.Sign() <= 0 || !quote.OutAmount.IsInt64() {
		return contract.Proposal{}, errs.NewCode(errs.Conflict, trading.NoRoute, "the trade would buy nothing")
	}
	var proposal contract.Proposal
	err = a.UoW.Do(ctx, func(tx *db.Tx) error {
		proposal, err = a.openProposal(ctx, tx, draft, asset.Mint, value, quote)
		return err
	})
	return proposal, err
}

func findByRequest(ctx context.Context, q db.Querier, draft Draft) (contract.Proposal, bool, error) {
	row, err := store.New(q).GetProposalByRequest(ctx, store.GetProposalByRequestParams{
		ProposerID: draft.ProposerID, RequestKey: draft.RequestKey,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Proposal{}, false, nil
	}
	if err != nil {
		return contract.Proposal{}, false, errs.Wrap(err, "find proposal by request")
	}
	proposal, err := toProposal(row)
	return proposal, err == nil, err
}

func (a App) tradableAsset(ctx context.Context, id uuid.UUID) (market.Asset, error) {
	asset, err := a.Assets.Asset(ctx, a.UoW, id)
	if err != nil {
		return market.Asset{}, err
	}
	switch asset.Tradability {
	case market.Tradable:
		return asset, nil
	case market.Paused:
		return market.Asset{}, errs.NewCode(errs.Conflict, market.AssetPaused, "trading in the asset is paused")
	case market.Untradable:
		return market.Asset{}, errs.NewCode(errs.Conflict, market.AssetUntradable, "the asset is not tradable")
	default:
		return market.Asset{}, errs.New(errs.Internal, "unknown tradability "+string(asset.Tradability))
	}
}

func (a App) markValue(ctx context.Context, draft Draft, asset market.Asset) (*big.Int, error) {
	prices, err := a.Prices.Latest(ctx, a.UoW, []uuid.UUID{draft.AssetID})
	if err != nil {
		return nil, err
	}
	price, now := prices[draft.AssetID], a.Now()
	if price.MicrosPerShare == nil || price.MicrosPerShare.Sign() <= 0 || now.Sub(price.At) > maxPriceAge {
		return nil, errs.NewCode(errs.Unavailable, market.PriceUnavailable, "the asset has no live price")
	}
	if draft.Side == contract.Buy {
		return big.NewInt(draft.Amount), nil
	}
	shares := asset.SharesPerToken(now)
	return domain.Mark{
		MicrosPerShare: price.MicrosPerShare, Decimals: asset.Decimals,
		SharesNum: shares.Num, SharesDen: shares.Den,
	}.Value(draft.Amount), nil
}

func (a App) openProposal(
	ctx context.Context, tx *db.Tx, draft Draft, mint string, value *big.Int, quote trading.Quote,
) (contract.Proposal, error) {
	group, err := a.Cabals.Cabal(ctx, tx, draft.CabalID)
	if err != nil {
		return contract.Proposal{}, err
	}
	rules := group.Rules
	if err := a.checkPot(ctx, tx, draft, mint, value, rules.MaxTradeBps); err != nil {
		return contract.Proposal{}, err
	}
	voters, err := a.Members.VoterSet(ctx, tx, draft.CabalID)
	if err != nil {
		return contract.Proposal{}, err
	}
	voterCount := int32(len(voters)) //nolint:gosec // a cabal never nears 2^31 members
	row, err := store.New(tx).InsertProposal(ctx, store.InsertProposalParams{
		ProposerID: draft.ProposerID, RequestKey: draft.RequestKey, CabalID: draft.CabalID,
		Side: store.TradeSide(draft.Side), AssetID: draft.AssetID, Amount: numeric(draft.Amount),
		QuoteOutAmount: numeric(quote.OutAmount.Int64()), QuotedAt: quote.At,
		ThresholdVotes: domain.ThresholdVotes(voterCount, rules.Threshold == cabal.Unanimous), VoterCount: voterCount,
		SlippageBps: rules.SlippageBps, MaxTradeBps: rules.MaxTradeBps,
		ExpirySeconds: rules.ProposalExpirySeconds,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		earlier, _, err := findByRequest(ctx, tx, draft)
		return earlier, err
	}
	if err != nil {
		return contract.Proposal{}, errs.Wrap(err, "insert proposal")
	}
	if err := a.requireActive(ctx, tx, draft.ProposerID); err != nil {
		return contract.Proposal{}, err
	}
	proposal, err := toProposal(row)
	if err != nil {
		return contract.Proposal{}, err
	}
	return startVote(ctx, tx, proposal, voters)
}

func (a App) checkPot(
	ctx context.Context, tx *db.Tx, draft Draft, mint string, value *big.Int, maxTradeBps int32,
) error {
	pot, err := a.Pots.Snapshot(ctx, tx, draft.CabalID)
	if err != nil {
		return err
	}
	if !pot.IsPriced {
		return errs.NewCode(errs.Unavailable, market.PriceUnavailable, "a stock in the pot has no fresh price")
	}
	input := a.USDC
	if draft.Side == contract.Sell {
		input = mint
	}
	available := pot.Treasury[input]
	if available == nil {
		available = new(big.Int)
	}
	return domain.Trade{
		Side: draft.Side, Amount: draft.Amount, Available: available, ValueMicros: value,
		PotMicros: pot.Value, MaxTradeBps: maxTradeBps,
	}.Check()
}

func startVote(
	ctx context.Context, tx *db.Tx, proposal contract.Proposal, voters []uuid.UUID,
) (contract.Proposal, error) {
	q := store.New(tx)
	err := q.InsertBallots(ctx, store.InsertBallotsParams{ProposalID: proposal.ID, VoterIds: voters})
	if err != nil {
		return contract.Proposal{}, errs.Wrap(err, "insert ballots")
	}
	if _, err := q.CastBallot(ctx, store.CastBallotParams{
		ProposalID: proposal.ID, VoterID: proposal.ProposerID, Choice: store.VoteChoiceYes,
	}); err != nil {
		return contract.Proposal{}, errs.Wrap(err, "cast the proposer's ballot")
	}
	proposer := events.ByUser(proposal.ProposerID)
	if err := emit(ctx, tx, proposal.ID, proposer, contract.ProposalCreated{
		ProposalID: proposal.ID, CabalID: proposal.CabalID, ProposerID: proposal.ProposerID,
		Side: proposal.Side, AssetID: proposal.AssetID, Amount: proposal.Amount,
	}); err != nil {
		return contract.Proposal{}, err
	}
	proposal.Status, err = closeIfDecided(ctx, tx, proposal, proposer)
	return proposal, err
}
