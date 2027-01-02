package app_test

import (
	"context"
	"encoding/json"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

type (
	cabalReader  = cabal.Cabals
	memberReader = cabal.Members
	peopleReader = identity.Users
)

type neighbours struct {
	market.Assets
	cabalReader
	memberReader
	peopleReader

	voters []uuid.UUID
	now    time.Time
}

func (neighbours) Profiles(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]identity.Profile, error) {
	return map[uuid.UUID]identity.Profile{}, nil
}

func (neighbours) Standing(context.Context, db.Querier, uuid.UUID) (identity.Standing, error) {
	return identity.Active, nil
}

func (neighbours) IsAdmin(context.Context, db.Querier, uuid.UUID) (bool, error) { return false, nil }

func (neighbours) Cabal(context.Context, db.Querier, uuid.UUID) (cabal.Cabal, error) {
	return cabal.Cabal{Rules: cabal.Rules{ProposalExpirySeconds: 3600, SlippageBps: 100, MaxTradeBps: 10_000}}, nil
}

func (neighbours) IsMember(context.Context, db.Querier, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func (n neighbours) VoterSet(context.Context, db.Querier, uuid.UUID) ([]uuid.UUID, error) {
	return n.voters, nil
}

func (neighbours) Asset(context.Context, db.Querier, uuid.UUID) (market.Asset, error) {
	return market.Asset{Tradability: market.Tradable}, nil
}

func (n neighbours) Latest(_ context.Context, _ db.Querier, ids []uuid.UUID) (map[uuid.UUID]market.Price, error) {
	return map[uuid.UUID]market.Price{ids[0]: {MicrosPerShare: big.NewInt(1_000_000), At: n.now}}, nil
}

func (n neighbours) Quote(context.Context, string, trading.Side, *big.Int) (trading.Quote, error) {
	return trading.Quote{OutAmount: big.NewInt(500), At: n.now}, nil
}

func (neighbours) HasLiveSwapFor(context.Context, *db.Tx, uuid.UUID) (bool, error) { return false, nil }

func (neighbours) LockCabal(ctx context.Context, tx *db.Tx, id uuid.UUID) error {
	return tx.Lock(ctx, db.CabalLock, id)
}

func (neighbours) Snapshot(context.Context, *db.Tx, uuid.UUID) (treasury.PotSnapshot, error) {
	return treasury.PotSnapshot{
		Treasury: map[string]*big.Int{"usdc": big.NewInt(1_000_000)}, Value: big.NewInt(1_000_000), IsPriced: true,
	}, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func insert(t *testing.T, uow *db.UnitOfWork, sql string, args ...any) (id uuid.UUID) {
	t.Helper()
	must(t, uow.QueryRow(t.Context(), sql+" RETURNING id", args...).Scan(&id))
	return id
}

func TestFlowMain(t *testing.T) {
	t.Parallel()
	ctx, uow := t.Context(), db.New(testkit.DB(t))
	ana := insert(t, uow, `INSERT INTO users (privy_user_id) VALUES ('ana')`)
	ben := insert(t, uow, `INSERT INTO users (privy_user_id) VALUES ('ben')`)
	group := insert(t, uow, `INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ('Chip fans', $1, 'ABCDEFGH', 'open', 'all', 'majority', 3600)`, ana)
	asset := insert(t, uow, `INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ('NVDAx', 'mint', 8, 'NVIDIA', true)`)
	n := neighbours{voters: []uuid.UUID{ana, ben}, now: time.Unix(1_800_000_000, 0)}
	a := app.App{
		UoW: uow, Users: n, Cabals: n, Members: n, Assets: n, Prices: n, Quotes: n, Swaps: n, Pots: n, USDC: "usdc",
		Now: func() time.Time { return n.now },
	}
	proposal, err := a.ProposeTrade(ctx, app.Draft{
		RequestKey: asset, CabalID: group, ProposerID: ana, Side: contract.Buy, AssetID: asset, Amount: 250_000,
	})
	must(t, err)
	votes, err := a.CastVote(ctx, proposal.ID, ben, contract.Yes)
	must(t, err)
	if votes.Card.Status != contract.Passed || len(votes.Names) != 2 {
		t.Fatalf("the deciding vote returned %+v", votes)
	}
	var passed contract.ProposalPassed
	var body []byte
	must(t, uow.QueryRow(ctx, `SELECT payload FROM events WHERE type = 'proposal.passed'`).Scan(&body))
	must(t, json.Unmarshal(body, &passed))
	passed.QuotedAt = passed.QuotedAt.Local()
	if want := (contract.ProposalPassed{
		ProposalID: proposal.ID, CabalID: group, Side: contract.Buy, AssetID: asset, Amount: 250_000,
		QuoteOutAmount: 500, QuotedAt: n.now, SlippageBps: 100, MaxTradeBps: 10_000,
	}); passed != want {
		t.Fatalf("trading is told %+v, want %+v", passed, want)
	}
	must(t, uow.Do(ctx, func(tx *db.Tx) error {
		payload := json.RawMessage(`{"proposal_id":"` + proposal.ID.String() + `"}`)
		return a.RecordTradeOutcome(ctx, tx, events.Envelope{
			Event: events.Event{Type: "trade.confirmed", Version: 1, Payload: payload},
		})
	}))
	proposal, err = app.Proposals{}.Proposal(ctx, uow, proposal.ID)
	must(t, err)
	var types []string
	must(t, uow.QueryRow(ctx, `SELECT array_agg(type ORDER BY occurred_at) FROM events`).Scan(&types))
	want := []string{"proposal.created", "vote.cast", "proposal.passed"}
	if proposal.Status != contract.Executed || !slices.Equal(types, want) {
		t.Fatalf("ended %s after %v", proposal.Status, types)
	}
}
