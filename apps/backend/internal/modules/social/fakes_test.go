package social_test

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cabal "github.com/monaco/monaco/apps/backend/internal/modules/cabal/contract"
	governance "github.com/monaco/monaco/apps/backend/internal/modules/governance/contract"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	market "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	trading "github.com/monaco/monaco/apps/backend/internal/modules/trading/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type users struct{ identity.Users }

func (users) Profiles(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]identity.Profile, error) {
	rows, err := q.Query(ctx, `SELECT id, display_name, CASE WHEN deleted_at IS NOT NULL THEN 'deleted'
		WHEN banned_at IS NOT NULL THEN 'banned' ELSE 'active' END FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	profiles := map[uuid.UUID]identity.Profile{}
	var p identity.Profile
	_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.DisplayName, &p.Standing}, func() error {
		profiles[p.ID] = p
		return nil
	})
	return profiles, err
}

func (u users) Standing(ctx context.Context, q db.Querier, id uuid.UUID) (identity.Standing, error) {
	profiles, err := u.Profiles(ctx, q, []uuid.UUID{id})
	if err == nil && profiles[id].ID != id {
		err = errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
	}
	return profiles[id].Standing, err
}

func (users) IsAdmin(ctx context.Context, q db.Querier, id uuid.UUID) (isAdmin bool, err error) {
	err = q.QueryRow(ctx, `SELECT is_admin FROM users WHERE id = $1`, id).Scan(&isAdmin)
	return isAdmin, err
}

type blocks struct{}

func (blocks) Block(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, blocker, blocked)
	return tag.RowsAffected() == 1, err
}

func (blocks) Unblock(ctx context.Context, tx *db.Tx, blocker, blocked uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, blocker, blocked)
	return tag.RowsAffected() == 1, err
}

func (b blocks) IsBlockedEither(ctx context.Context, q db.Querier, one, other uuid.UUID) (isBlocked bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT FROM user_blocks
		WHERE (blocker_id, blocked_id) IN (($1, $2), ($2, $1)))`, one, other).Scan(&isBlocked)
	return isBlocked, err
}

func (blocks) BlockedEither(ctx context.Context, q db.Querier, id uuid.UUID) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT CASE WHEN blocker_id = $1 THEN blocked_id ELSE blocker_id END
		FROM user_blocks WHERE $1 IN (blocker_id, blocked_id)`, id)
}

type (
	otherCabalCalls  = cabal.Cabals
	otherMemberCalls = cabal.Members
)

type cabals struct{ otherCabalCalls }

func (cabals) Cabals(ctx context.Context, q db.Querier, wanted []uuid.UUID) (map[uuid.UUID]cabal.Cabal, error) {
	rows, err := q.Query(ctx, `SELECT id, name, status::text FROM cabals WHERE id = ANY($1)`, wanted)
	if err != nil {
		return nil, err
	}
	found := map[uuid.UUID]cabal.Cabal{}
	var c cabal.Cabal
	_, err = pgx.ForEachRow(rows, []any{&c.ID, &c.Name, &c.Status}, func() error {
		found[c.ID] = c
		return nil
	})
	return found, err
}

type members struct{ otherMemberCalls }

func (members) IsMember(ctx context.Context, q db.Querier, cabalID, userID uuid.UUID) (isMember bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT FROM cabal_members
		WHERE cabal_id = $1 AND user_id = $2 AND status = 'active')`, cabalID, userID).Scan(&isMember)
	return isMember, err
}

func (members) Members(ctx context.Context, q db.Querier, cabalID uuid.UUID) ([]cabal.Member, error) {
	rows, err := q.Query(ctx, `SELECT user_id, last_seen_at FROM cabal_members
		WHERE cabal_id = $1 AND status = 'active'`, cabalID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (cabal.Member, error) {
		var member cabal.Member
		var seenAt *time.Time
		err := row.Scan(&member.UserID, &seenAt)
		if seenAt != nil {
			member.LastSeenAt = *seenAt
		}
		return member, err
	})
}

func (members) CabalsOf(ctx context.Context, q db.Querier, userID uuid.UUID) ([]uuid.UUID, error) {
	return ids(ctx, q, `SELECT cabal_id FROM cabal_members WHERE user_id = $1 AND status = 'active'`, userID)
}

func (members) MarkSeen(ctx context.Context, tx *db.Tx, cabalID, userID uuid.UUID, at time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE cabal_members SET last_seen_at = $3 WHERE cabal_id = $1 AND user_id = $2
		AND (last_seen_at IS NULL OR last_seen_at < $3)`, cabalID, userID, at)
	return tag.RowsAffected() == 1, err
}

func ids(ctx context.Context, q db.Querier, sql string, arg uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, sql, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

type proposals struct {
	governance.Proposals
	askedBy uuid.UUID
	totals  *governance.Totals
}

func (*proposals) Proposal(_ context.Context, _ db.Querier, id uuid.UUID) (governance.Proposal, error) {
	return governance.Proposal{ID: id, Side: governance.Buy, Amount: 5_000_000}, nil
}

func (p *proposals) Card(_ context.Context, _ db.Querier, _, viewer uuid.UUID) (governance.Card, error) {
	p.askedBy = viewer
	return governance.Card{Status: governance.Open, VotedCount: 1, VoterCount: 3, Totals: p.totals}, nil
}

type trades struct{}

func (trades) Cards(_ context.Context, _ db.Querier, wanted []uuid.UUID) (map[uuid.UUID]trading.Card, error) {
	cards := map[uuid.UUID]trading.Card{}
	for _, id := range wanted {
		cards[id] = trading.Card{Side: trading.Buy, Spent: big.NewInt(5_000_000), Received: big.NewInt(20_000_000)}
	}
	return cards, nil
}

type catalog struct{}

func (catalog) ByMint(ctx context.Context, q db.Querier, mints []string) (map[string]market.Asset, error) {
	rows, err := q.Query(ctx, `SELECT mint, id FROM assets WHERE mint = ANY($1)`, mints)
	if err != nil {
		return nil, err
	}
	assets := map[string]market.Asset{}
	var asset market.Asset
	_, err = pgx.ForEachRow(rows, []any{&asset.Mint, &asset.ID}, func() error {
		assets[asset.Mint] = asset
		return nil
	})
	return assets, err
}

type published struct {
	channel, id string
	body        map[string]any
}

type ably struct {
	isDown    bool
	published []published
	revoked   []uuid.UUID
}

func (a *ably) Publish(_ context.Context, channel, messageID string, body json.RawMessage) error {
	if a.isDown {
		return io.ErrUnexpectedEOF
	}
	message := published{channel: channel, id: messageID}
	err := json.Unmarshal(body, &message.body)
	a.published = append(a.published, message)
	return err
}

func (*ably) Token(_ context.Context, _ uuid.UUID, channels []string) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"channels": channels})
}

func (a *ably) Revoke(_ context.Context, userID uuid.UUID) error {
	a.revoked = append(a.revoked, userID)
	return nil
}

type gauge struct{ open atomic.Int64 }

func (g *gauge) SetOpenReports(_ context.Context, open int64) { g.open.Store(open) }
