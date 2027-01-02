package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/funding/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/funding/domain"
	identity "github.com/monaco/monaco/apps/backend/internal/modules/identity/contract"
	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

const onrampLinkFor = 15 * time.Minute

type OnrampSession struct {
	ID        uuid.UUID
	LinkToken string
	ExpiresAt time.Time
}

type OpenedOnramp struct {
	ID            uuid.UUID
	WalletAddress string
}

type OnrampReport struct {
	UserID         uuid.UUID
	SessionID      uuid.UUID
	Status         ledger.OpStatus
	PrivySessionID string
}

func (a App) CreateOnrampSession(ctx context.Context, userID uuid.UUID, clientKey string) (OnrampSession, error) {
	var random [32]byte
	_, _ = rand.Read(random[:])
	token := base64.RawURLEncoding.EncodeToString(random[:])
	expiresAt := a.Now().Add(onrampLinkFor)
	session := OnrampSession{LinkToken: token, ExpiresAt: expiresAt}
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		op, opening, err := a.Ledger.Open(ctx, tx, ledger.OpenOp{
			Kind: ledger.OpOnramp, Status: ledger.Created, RequestKey: domain.OnrampKey(userID, clientKey),
			UserID: userID, Asset: a.USDC,
			Detail: opDetail{LinkTokenHash: hashLinkToken(token), LinkExpiresAt: &expiresAt},
		})
		if err == nil && opening == ledger.IsExisting {
			return errs.New(errs.Conflict, "the link of this session was already given out, start a new one")
		}
		session.ID = op.ID
		return err
	})
	if err != nil {
		return OnrampSession{}, err
	}
	return session, nil
}

func (a App) ExchangeOnrampToken(ctx context.Context, token string) (OpenedOnramp, error) {
	var opened OpenedOnramp
	err := a.UoW.Do(ctx, func(tx *db.Tx) error {
		op, isFound, err := a.Reader.OnrampByLinkToken(ctx, tx, hashLinkToken(token))
		if err != nil {
			return err
		}
		if !isFound {
			return onrampLinkInvalid()
		}
		now := a.Now()
		if err := checkOnrampLink(op, now); err != nil {
			return err
		}
		isMoved, err := a.moveOnramp(ctx, tx, op, ledger.Opened, opDetail{OpenedAt: &now}, events.ByUser(op.UserID))
		if err != nil {
			return err
		}
		if !isMoved {
			return onrampLinkInvalid()
		}
		wallet, err := a.Wallets.Get(ctx, tx, identity.OfUser(op.UserID))
		opened = OpenedOnramp{ID: op.ID, WalletAddress: wallet.Address}
		return err
	})
	return opened, err
}

func checkOnrampLink(op ledger.Op, now time.Time) error {
	detail, err := detailOf(op)
	if err != nil {
		return err
	}
	isLapsed := op.Status == ledger.Created && !now.Before(*detail.LinkExpiresAt)
	if isLapsed || op.Status == ledger.Expired && detail.OpenedAt == nil {
		return errs.NewCode(errs.Conflict, contract.OnrampLinkExpired, "the card deposit link has expired")
	}
	if op.Status != ledger.Created {
		return onrampLinkInvalid()
	}
	return nil
}

func (a App) ReportOnrampStatus(ctx context.Context, report OnrampReport) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		if err := a.Ledger.LockUser(ctx, tx, report.UserID); err != nil {
			return err
		}
		op, err := a.Reader.Op(ctx, tx, report.SessionID)
		if err != nil {
			return err
		}
		if op.Kind != ledger.OpOnramp {
			return errs.New(errs.NotFound, "no such card deposit")
		}
		if op.UserID != report.UserID {
			return errs.New(errs.Forbidden, "the card deposit belongs to someone else")
		}
		if op.Status == report.Status {
			return nil
		}
		if op.Status != ledger.Opened {
			return onrampInvalidTransition(op.Status, report.Status)
		}
		patch := opDetail{PrivySessionID: report.PrivySessionID}
		isMoved, err := a.moveOnramp(ctx, tx, op, report.Status, patch, events.ByUser(op.UserID))
		if err == nil && !isMoved {
			return onrampInvalidTransition(op.Status, report.Status)
		}
		return err
	})
}

func (a App) expireOnrampLinks(ctx context.Context) error {
	return a.eachOp(ctx, ledger.OpOnramp, []ledger.OpStatus{ledger.Created},
		func(ctx context.Context, op ledger.Op) error {
			detail, err := detailOf(op)
			if err != nil || a.Now().Before(*detail.LinkExpiresAt) {
				return err
			}
			return a.UoW.Do(ctx, func(tx *db.Tx) error {
				_, err := a.moveOnramp(ctx, tx, op, ledger.Expired, nil, events.BySystem())
				return err
			})
		})
}

func (a App) moveOnramp(
	ctx context.Context, tx *db.Tx, op ledger.Op, to ledger.OpStatus, patch any, actor events.Actor,
) (bool, error) {
	isMoved, err := a.Ledger.Move(ctx, tx, op.ID, op.Status, to, patch)
	if err != nil || !isMoved {
		return false, err
	}
	return true, emit(ctx, tx, op.ID, actor, contract.OnrampStatusChanged{
		OpID: op.ID, UserID: op.UserID, From: string(op.Status), To: string(to),
	})
}

func hashLinkToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func onrampLinkInvalid() error {
	return errs.NewCode(errs.InvalidInput, contract.OnrampLinkInvalid, "the card deposit link is unknown or used")
}

func onrampInvalidTransition(from, to ledger.OpStatus) error {
	return errs.NewCode(errs.Conflict, contract.OnrampInvalidTransition,
		"a card deposit cannot go from "+string(from)+" to "+string(to))
}
