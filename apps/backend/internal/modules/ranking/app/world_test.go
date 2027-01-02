package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

const (
	usdc   = "USDC"
	stock  = "TSLAx"
	dollar = 1_000_000
	token  = 100_000_000
)

type world struct {
	t         *testing.T
	uow       *db.UnitOfWork
	now       time.Time
	prices    map[uuid.UUID]market.Price
	published *published
	log       *bytes.Buffer
	jobs      ranking.Jobs
	boards    app.Boards
	asset     market.Asset
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, uow: db.New(testkit.DB(t)), prices: map[uuid.UUID]market.Price{},
		published: &published{}, log: &bytes.Buffer{},
	}
	fakes := sqlFakes{w: w}
	w.jobs = ranking.NewJobs(ranking.JobDeps{
		UoW:       w.uow,
		Cabals:    fakes,
		Pots:      fakes,
		Ledger:    fakes,
		Catalog:   fakes,
		USDC:      usdc,
		Prices:    fakes,
		History:   fakes,
		Publisher: w.published,
		Log:       slog.New(slog.NewJSONHandler(w.log, nil)),
		Now:       func() time.Time { return w.now },
	})
	w.boards = app.Boards{
		UoW: w.uow, Census: fakes, Cabals: fakes, Members: fakes, People: fakes, Blocks: fakes, Follows: fakes,
	}
	must(t, w.uow.QueryRow(t.Context(), `SELECT now()`).Scan(&w.now))
	w.asset = market.Asset{Mint: stock, Decimals: 8, Multiplier: market.Multiplier{Num: 1, Den: 1}}
	w.asset.ID = w.insert(`INSERT INTO assets (symbol, mint, decimals, display_name, issuer_tradable)
		VALUES ($1, $1, 8, 'Tesla', true) RETURNING id`, stock)
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (w *world) insert(sql string, args ...any) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	must(w.t, w.uow.QueryRow(w.t.Context(), sql, args...).Scan(&id))
	return id
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.uow.Exec(w.t.Context(), sql, args...)
	must(w.t, err)
}

func (w *world) newUser(name string) uuid.UUID {
	w.t.Helper()
	return w.insert(`INSERT INTO users (privy_user_id, handle, display_name) VALUES ($1, $1, $1) RETURNING id`, name)
}

func (w *world) newCabal(joinCode string, members ...uuid.UUID) uuid.UUID {
	w.t.Helper()
	id := w.insert(`INSERT INTO cabals
		(name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
		VALUES ($2, $1, $2, 'open', 'all', 'majority', 3600) RETURNING id`, members[0], joinCode)
	for i, member := range members {
		role := "member"
		if i == 0 {
			role = "creator"
		}
		w.exec(`INSERT INTO cabal_members (cabal_id, user_id, role, status, joined_at)
			VALUES ($1, $2, $3::member_role, 'active', now())`, id, member, role)
	}
	return id
}

func (w *world) price(micros int64, at time.Time) {
	w.prices[w.asset.ID] = market.Price{MicrosPerShare: big.NewInt(micros), At: at}
}

func (w *world) openOp(kind, status, asset string, amount, units any, user, cabal, proposal any, side any) uuid.UUID {
	w.t.Helper()
	return w.insert(`INSERT INTO money_ops
		(kind, status, request_key, asset, amount, units, user_id, cabal_id, proposal_id, side)
		VALUES ($1, $2, gen_random_uuid()::text, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		kind, status, asset, amount, units, user, cabal, proposal, side)
}

func (w *world) post(opID, cabal uuid.UUID, kind string, entries ...ledger.Entry) {
	w.t.Helper()
	ctx := w.t.Context()
	must(w.t, w.uow.Do(ctx, func(tx *db.Tx) error {
		var txnID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO ledger_txns (op_id, kind, cabal_id, cabal_seq)
			VALUES ($1, $2, $3, (SELECT coalesce(max(cabal_seq), 0) + 1 FROM ledger_txns WHERE cabal_id = $3))
			RETURNING id`, opID, kind, cabal).Scan(&txnID); err != nil {
			return err
		}
		for _, e := range entries {
			if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries VALUES ($1, $2, $3, $4, $5, $6::text::numeric)`,
				txnID, e.Owner.Kind, e.Owner.ID, e.Account, e.Asset, e.Amount.String()); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO balances (owner_kind, owner_id, account, asset, amount)
				VALUES ($1, $2, $3, $4, 0) ON CONFLICT DO NOTHING`,
				e.Owner.Kind, e.Owner.ID, e.Account, e.Asset); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE balances SET amount = amount + $5::text::numeric
				WHERE owner_kind = $1 AND owner_id = $2 AND account = $3 AND asset = $4`,
				e.Owner.Kind, e.Owner.ID, e.Account, e.Asset, e.Amount.String()); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE ledger_txns SET applied = true WHERE id = $1`, txnID)
		return err
	}))
}

func entry(owner ledger.Owner, account ledger.Account, asset string, amount int64) ledger.Entry {
	return ledger.Entry{Owner: owner, Account: account, Asset: asset, Amount: ledger.NewAmount(amount)}
}

func (w *world) fund(cabal, user uuid.UUID, micros, shares int64) {
	w.t.Helper()
	pot, member := ledger.Cabal(cabal), ledger.User(user)
	w.post(w.openOp("fund", "settled", usdc, micros, nil, user, cabal, nil, nil), cabal, "fund_mint",
		entry(member, ledger.External, usdc, -micros), entry(pot, ledger.Treasury, usdc, micros),
		entry(pot, ledger.Issued, ledger.SharesOf(cabal), -shares),
		entry(member, ledger.Shares, ledger.SharesOf(cabal), shares))
}

func (w *world) buy(cabal, proposer uuid.UUID, micros, units int64) {
	w.t.Helper()
	w.swap(cabal, proposer, "buy", micros, nil, micros, units)
}

func (w *world) sell(cabal, proposer uuid.UUID, micros, units int64) {
	w.t.Helper()
	w.swap(cabal, proposer, "sell", nil, units, -micros, -units)
}

func (w *world) swap(cabal, proposer uuid.UUID, side string, opAmount, opUnits any, paid, got int64) {
	w.t.Helper()
	proposal := w.insert(`INSERT INTO proposals (cabal_id, proposer_id, side, asset_id, amount, quote_out_amount,
		quoted_at, threshold_votes, voter_count, slippage_bps, max_trade_bps, expires_at)
		VALUES ($1, $2, $3::trade_side, $4, 1, 1, now(), 1, 1, 100, 10000, now()) RETURNING id`,
		cabal, proposer, side, w.asset.ID)
	pot := ledger.Cabal(cabal)
	w.post(w.openOp("swap", "confirmed", stock, opAmount, opUnits, nil, cabal, proposal, side), cabal, "swap_fill",
		entry(pot, ledger.Treasury, usdc, -paid), entry(pot, ledger.External, usdc, paid),
		entry(pot, ledger.Treasury, stock, got), entry(pot, ledger.External, stock, -got))
}

func (w *world) cashOut(cabal, user uuid.UUID, shares, micros int64) {
	w.t.Helper()
	pot, member := ledger.Cabal(cabal), ledger.User(user)
	op := w.openOp("cash_out", "completed", ledger.SharesOf(cabal), nil, shares, user, cabal, nil, nil)
	w.post(op, cabal, "cash_out_start",
		entry(pot, ledger.Treasury, usdc, -micros), entry(pot, ledger.CashOut, usdc, micros),
		entry(pot, ledger.Issued, ledger.SharesOf(cabal), shares),
		entry(member, ledger.Shares, ledger.SharesOf(cabal), -shares))
	w.post(op, cabal, "cash_out_pay",
		entry(pot, ledger.CashOut, usdc, -micros), entry(member, ledger.Wallet, usdc, micros))
}

func (w *world) valueAt(at time.Time) {
	w.t.Helper()
	w.now = at
	if price, isPriced := w.prices[w.asset.ID]; isPriced {
		price.At = at
		w.prices[w.asset.ID] = price
	}
	must(w.t, w.jobs.RunValuation(w.t.Context()))
}

func (w *world) points(cabal uuid.UUID) []string {
	w.t.Helper()
	var points []string
	must(w.t, w.uow.QueryRow(w.t.Context(), `SELECT
		coalesce(array_agg(concat_ws('/', value, total_shares, cabal_seq) ORDER BY ts), '{}')
		FROM value_points WHERE subject_kind = 'cabal' AND subject_id = $1`, cabal).Scan(&points))
	return points
}

func (w *world) requirePoints(cabal uuid.UUID, want ...string) {
	w.t.Helper()
	if got := w.points(cabal); !slices.Equal(got, want) {
		w.t.Fatalf("the pot's history is %v, want %v", got, want)
	}
}

func (w *world) requireSnapshots(want int) {
	w.t.Helper()
	var got int
	must(w.t, w.uow.QueryRow(w.t.Context(),
		`SELECT count(*) FROM events WHERE type = 'ranking.snapshot_written'`).Scan(&got))
	if got != want {
		w.t.Fatalf("the outbox holds %d snapshots, want %d", got, want)
	}
}

func all(page domain.Range) domain.Page { return domain.Page{Range: page, Limit: 100} }

func line(score app.Score, name string) string {
	bps := "-"
	if score.ReturnBps != nil {
		bps = strconv.FormatInt(*score.ReturnBps, 10)
	}
	return fmt.Sprintf("%d %s %s %s %s", score.Rank, name, score.Value, score.Gain, bps)
}

func (w *world) requireLines(got []string, want []string) {
	w.t.Helper()
	if !slices.Equal(got, want) {
		w.t.Fatalf("the board reads\n%q, want\n%q", got, want)
	}
}

func (w *world) requireCabals(in domain.Range, want ...string) {
	w.t.Helper()
	board, err := w.boards.ReadCabalBoard(w.t.Context(), all(in))
	must(w.t, err)
	got := make([]string, 0, len(board.Rows))
	for _, row := range board.Rows {
		got = append(got, line(row.Score, row.Cabal.Name))
	}
	w.requireLines(got, want)
}

func (w *world) requirePeople(viewer uuid.UUID, in domain.Range, isFriendsOnly bool, want ...string) {
	w.t.Helper()
	board, err := w.boards.ReadPeopleBoard(w.t.Context(), viewer, all(in), isFriendsOnly)
	must(w.t, err)
	w.requireLines(people(board), want)
}

func (w *world) requireMembers(viewer, cabal uuid.UUID, in domain.Range, want ...string) {
	w.t.Helper()
	board, err := w.boards.ReadMembersBoard(w.t.Context(), viewer, cabal, all(in))
	must(w.t, err)
	w.requireLines(people(board), want)
}

func people(board app.Board[app.PersonRow]) []string {
	lines := make([]string, 0, len(board.Rows))
	for _, row := range board.Rows {
		lines = append(lines, line(row.Score, row.Person.Handle))
	}
	return lines
}

type published struct {
	mu       sync.Mutex
	channels []string
	failOn   string
}

func (p *published) Publish(_ context.Context, channel, _ string, _ json.RawMessage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if channel == p.failOn {
		return errs.New(errs.Unavailable, "ably is down")
	}
	p.channels = append(p.channels, channel)
	return nil
}

type (
	cabalReader   = cabal.Cabals
	memberReader  = cabal.Members
	peopleReader  = identity.Users
	blockReader   = identity.Blocks
	balanceReader = ledger.BalanceReader
	valueHistory  = market.History
)

type sqlFakes struct {
	cabalReader
	memberReader
	peopleReader
	blockReader
	balanceReader
	valueHistory

	w *world
}

func ids(ctx context.Context, q db.Querier, sql string, args ...any) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (sqlFakes) OpenOrClosedAfter(ctx context.Context, q db.Querier, after time.Time) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT id FROM cabals WHERE status <> 'closed' OR closed_at > $1 ORDER BY id`, after)
}

func (sqlFakes) Banned(ctx context.Context, q db.Querier) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT id FROM cabals WHERE banned_at IS NOT NULL`)
}

func (sqlFakes) Cabals(ctx context.Context, q db.Querier, cabalIDs []uuid.UUID) (map[uuid.UUID]cabal.Cabal, error) {
	rows, err := q.Query(ctx, `SELECT id, name FROM cabals WHERE id = ANY($1)`, cabalIDs)
	if err != nil {
		return nil, err
	}
	cards := map[uuid.UUID]cabal.Cabal{}
	var card cabal.Cabal
	_, err = pgx.ForEachRow(rows, []any{&card.ID, &card.Name}, func() error {
		cards[card.ID] = card
		return nil
	})
	return cards, err
}

func (sqlFakes) IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (bool, error) {
	members, err := sqlFakes{}.Members(ctx, q, cabalID)
	return slices.ContainsFunc(members, func(m cabal.Member) bool { return m.UserID == userID }), err
}

func (sqlFakes) Members(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]cabal.Member, error) {
	userIDs, err := ids(ctx, q, `SELECT user_id FROM cabal_members WHERE cabal_id = $1 AND status = 'active'`, cabalID)
	members := make([]cabal.Member, 0, len(userIDs))
	for _, userID := range userIDs {
		members = append(members, cabal.Member{UserID: userID})
	}
	return members, err
}

func (sqlFakes) Following(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT followee_id FROM follows WHERE follower_id = $1`, userID)
}

func (sqlFakes) Unlisted(ctx context.Context, q db.Querier) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT id FROM users WHERE banned_at IS NOT NULL OR deleted_at IS NOT NULL`)
}

func (sqlFakes) BlockedEither(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT blocked_id FROM user_blocks WHERE blocker_id = $1
		UNION SELECT blocker_id FROM user_blocks WHERE blocked_id = $1`, userID)
}

func (sqlFakes) Profiles(
	ctx context.Context, q db.Querier, userIDs []uuid.UUID,
) (map[uuid.UUID]identity.Profile, error) {
	rows, err := q.Query(ctx, `SELECT id, coalesce(handle, '') FROM users WHERE id = ANY($1)`, userIDs)
	if err != nil {
		return nil, err
	}
	profiles := map[uuid.UUID]identity.Profile{}
	var profile identity.Profile
	_, err = pgx.ForEachRow(rows, []any{&profile.ID, &profile.Handle}, func() error {
		profiles[profile.ID] = profile
		return nil
	})
	return profiles, err
}

func (sqlFakes) LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error {
	return tx.Lock(ctx, db.CabalLock, cabalID)
}

func (sqlFakes) Holders(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]ledger.Holder, error) {
	rows, err := q.Query(ctx, `SELECT owner_id, amount::text FROM balances
		WHERE account = 'shares' AND asset = $1 AND amount > 0`, ledger.SharesOf(cabalID))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ledger.Holder, error) {
		var holder ledger.Holder
		var shares string
		if err := r.Scan(&holder.UserID, &shares); err != nil {
			return holder, err
		}
		holder.Shares, err = ledger.ParseAmount(shares)
		return holder, err
	})
}

func (sqlFakes) CabalSeq(ctx context.Context, q db.Querier, cabalID uuid.UUID) (seq int64, err error) {
	err = q.QueryRow(ctx, `SELECT coalesce(max(cabal_seq), 0) FROM ledger_txns WHERE cabal_id = $1`, cabalID).Scan(&seq)
	return seq, err
}

func (sqlFakes) Snapshot(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) (treasury.PotSnapshot, error) {
	if !tx.Holds(db.CabalLock, cabalID) {
		return treasury.PotSnapshot{}, errs.New(errs.Internal, "money can move between the reads of one pot")
	}
	rows, err := tx.Query(ctx, `SELECT account::text, asset, amount::text FROM balances
		WHERE owner_kind = 'cabal' AND owner_id = $1 AND account IN ('treasury', 'venue', 'issued')`, cabalID)
	if err != nil {
		return treasury.PotSnapshot{}, err
	}
	pot := treasury.PotSnapshot{
		Treasury: map[string]*big.Int{}, Venue: map[string]*big.Int{}, TotalShares: new(big.Int),
	}
	var account, asset, text string
	_, err = pgx.ForEachRow(rows, []any{&account, &asset, &text}, func() error {
		amount, err := ledger.ParseAmount(text)
		switch account {
		case "issued":
			pot.TotalShares = amount.Neg().Big()
		case "venue":
			pot.Venue[asset] = amount.Big()
		default:
			pot.Treasury[asset] = amount.Big()
		}
		return err
	})
	return pot, err
}

func (f sqlFakes) Latest(context.Context, db.Querier, []uuid.UUID) (map[uuid.UUID]market.Price, error) {
	return f.w.prices, nil
}

func (f sqlFakes) ByMint(context.Context, db.Querier, []string) (map[string]market.Asset, error) {
	return map[string]market.Asset{stock: f.w.asset}, nil
}

func (sqlFakes) Append(ctx context.Context, tx *db.Tx, at time.Time, points []market.CabalPoint) error {
	for _, p := range points {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO value_points (subject_kind, subject_id, ts, value, total_shares, cabal_seq)
			VALUES ('cabal', $1, $2, $3::text::numeric, $4::text::numeric, $5) ON CONFLICT DO NOTHING`,
			p.CabalID,
			at,
			p.PotMicros.String(),
			p.TotalShares.String(),
			p.CabalSeq,
		); err != nil {
			return err
		}
	}
	return nil
}
