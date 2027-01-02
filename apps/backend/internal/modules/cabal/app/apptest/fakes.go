package apptest

import (
	"context"
	"io"
	"math/big"
	"strconv"
	"sync"
	"testing"

	"github.com/google/uuid"

	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	treasury "github.com/monaco/monaco/apps/backend/internal/modules/treasury/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/auth"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type People struct {
	identity.PushSwitches
	mu       sync.Mutex
	profiles map[uuid.UUID]identity.Profile
	admins   map[uuid.UUID]bool
}

func NewPeople() *People {
	return &People{profiles: map[uuid.UUID]identity.Profile{}, admins: map[uuid.UUID]bool{}}
}

func (p *People) SignUp(tb testing.TB, q db.Querier, handle string) uuid.UUID {
	tb.Helper()
	var id uuid.UUID
	if err := q.QueryRow(tb.Context(), `INSERT INTO users (privy_user_id, handle) VALUES ($1, $1) RETURNING id`,
		handle).Scan(&id); err != nil {
		tb.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.profiles[id] = identity.Profile{ID: id, Handle: handle, Standing: identity.Active}
	return id
}

func (p *People) SetStanding(id uuid.UUID, standing identity.Standing) {
	p.mu.Lock()
	defer p.mu.Unlock()
	profile := p.profiles[id]
	profile.Standing = standing
	p.profiles[id] = profile
}

func (p *People) Authenticate(ctx context.Context, token string) (uuid.UUID, error) {
	profile, err := p.ByHandle(ctx, nil, token)
	if err != nil {
		return uuid.Nil, errs.New(errs.Unauthorized, "unknown token")
	}
	return profile.ID, nil
}

func (p *People) Profiles(_ context.Context, _ db.Querier, ids []uuid.UUID) (map[uuid.UUID]identity.Profile, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	found := map[uuid.UUID]identity.Profile{}
	for _, id := range ids {
		found[id] = p.profiles[id]
	}
	return found, nil
}

func (p *People) ByHandle(_ context.Context, _ db.Querier, handle string) (identity.Profile, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, profile := range p.profiles {
		if profile.Handle == handle {
			return profile, nil
		}
	}
	return identity.Profile{}, errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
}

func (p *People) Standing(_ context.Context, _ db.Querier, id uuid.UUID) (identity.Standing, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	profile, isFound := p.profiles[id]
	if !isFound {
		return "", errs.NewCode(errs.NotFound, identity.UserNotFound, "no such person")
	}
	return profile.Standing, nil
}

func (p *People) IsAdmin(_ context.Context, _ db.Querier, id uuid.UUID) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.admins[id], nil
}

func (p *People) SetAdmin(_ context.Context, _ *db.Tx, id uuid.UUID, isAdmin bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.admins[id] = isAdmin
	return nil
}

type Blocks struct {
	identity.Blocks
	Blocked map[uuid.UUID]bool
}

func (b Blocks) IsBlockedEither(_ context.Context, _ db.Querier, x, y uuid.UUID) (bool, error) {
	return b.Blocked[x] || b.Blocked[y], nil
}

type Wallets struct{ identity.Wallets }

func (Wallets) ByAddress(ctx context.Context, q db.Querier, address string) (identity.Wallet, bool, error) {
	var ids []uuid.UUID
	err := q.QueryRow(ctx, `SELECT coalesce(array_agg(cabal_id), '{}') FROM wallets WHERE address = $1`,
		address).Scan(&ids)
	if err != nil || len(ids) == 0 {
		return identity.Wallet{}, false, errs.Wrap(err, "find wallet")
	}
	return identity.Wallet{Owner: identity.OfCabal(ids[0])}, true, nil
}

func (Wallets) AttachPotWallet(ctx context.Context, tx *db.Tx, cabalID uuid.UUID, wallet auth.Wallet) error {
	_, err := tx.Exec(ctx, `INSERT INTO wallets (owner_kind, cabal_id, privy_wallet_id, address)
		VALUES ('cabal', $1, $2, $3)`, cabalID, wallet.ID, wallet.Address)
	return errs.Wrap(err, "attach wallet")
}

type PotWallets struct {
	IsDown bool
	mu     sync.Mutex
	byKey  map[string]auth.Wallet
}

func (p *PotWallets) FindOrCreatePotWallet(_ context.Context, key string) (auth.Wallet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.IsDown {
		return auth.Wallet{}, errs.New(errs.Unavailable, "privy is down")
	}
	if p.byKey == nil {
		p.byKey = map[string]auth.Wallet{}
	}
	if _, isMade := p.byKey[key]; !isMade {
		n := strconv.Itoa(len(p.byKey) + 1)
		p.byKey[key] = auth.Wallet{ID: "pot-" + n, Address: "pot-address-" + n}
	}
	return p.byKey[key], nil
}

func (p *PotWallets) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.byKey)
}

type Treasury struct {
	Member           *big.Int
	Pot              *big.Int
	IsPotMoneyMoving bool
	IsPriced         bool
}

func (*Treasury) LockUser(ctx context.Context, tx *db.Tx, userID uuid.UUID) error {
	return tx.Lock(ctx, db.UserLock, userID)
}

func (*Treasury) LockCabal(ctx context.Context, tx *db.Tx, cabalID uuid.UUID) error {
	return tx.Lock(ctx, db.CabalLock, cabalID)
}

func (t *Treasury) Holding(ctx context.Context, tx *db.Tx, userID uuid.UUID) (treasury.Holding, error) {
	if !tx.Holds(db.UserLock, userID) {
		return treasury.Holding{}, errs.New(errs.Internal, "a fund can land after the shares are read")
	}
	var cabalIDs []uuid.UUID
	err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(cabal_id), '{}') FROM cabal_members WHERE user_id = $1`,
		userID).Scan(&cabalIDs)
	shares := map[uuid.UUID]*big.Int{}
	for _, cabalID := range cabalIDs {
		shares[cabalID] = t.Member
	}
	return treasury.Holding{Shares: shares, IsPotMoneyMoving: t.IsPotMoneyMoving}, errs.Wrap(err, "list cabals")
}

func (t *Treasury) Snapshot(_ context.Context, tx *db.Tx, cabalID uuid.UUID) (treasury.PotSnapshot, error) {
	if !tx.Holds(db.CabalLock, cabalID) {
		return treasury.PotSnapshot{}, errs.New(errs.Internal, "a fund can land after the pot is read")
	}
	pot := t.Pot
	if pot == nil {
		pot = new(big.Int)
	}
	return treasury.PotSnapshot{TotalShares: pot, Value: pot, IsPriced: t.IsPriced}, nil
}

type Pictures struct {
	IsDown bool
	Puts   int
}

func (p *Pictures) Put(context.Context, string, string, []byte) error {
	if p.IsDown {
		return io.ErrUnexpectedEOF
	}
	p.Puts++
	return nil
}

func (*Pictures) URL(key string) string { return "https://pictures.test/" + key }

type GlobalPause struct{}

func (GlobalPause) IsOn(ctx context.Context, q db.Querier) (bool, error) {
	var isOn bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT FROM ops_settings WHERE name = 'global_pause')`).Scan(&isOn)
	return isOn, errs.Wrap(err, "read setting")
}

func (GlobalPause) Set(ctx context.Context, tx *db.Tx, isOn bool, adminID uuid.UUID) (bool, error) {
	if isOn {
		done, err := tx.Exec(ctx, `INSERT INTO ops_settings (name, value, updated_by)
			VALUES ('global_pause', 'true', $1) ON CONFLICT DO NOTHING`, adminID)
		return done.RowsAffected() == 1, errs.Wrap(err, "set setting")
	}
	done, err := tx.Exec(ctx, `DELETE FROM ops_settings WHERE name = 'global_pause'`)
	return done.RowsAffected() == 1, errs.Wrap(err, "clear setting")
}
