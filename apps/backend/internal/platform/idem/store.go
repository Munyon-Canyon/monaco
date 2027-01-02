package idem

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	RequestInProgress errs.Code = "RequestInProgress"

	claimFor = 30 * time.Second
	keepFor  = 24 * time.Hour
)

type Reply struct {
	Status int32
	Body   []byte
}

type Claim struct {
	Stored *Reply
	user   uuid.UUID
	key    string
	until  time.Time
}

type Store struct {
	uow *db.UnitOfWork
	now func() time.Time
}

func NewStore(uow *db.UnitOfWork, now func() time.Time) *Store {
	return &Store{uow: uow, now: now}
}

func (s *Store) Claim(ctx context.Context, user uuid.UUID, key string, requestHash []byte) (Claim, error) {
	now := s.now().Truncate(time.Microsecond)
	claim := Claim{user: user, key: key, until: now.Add(claimFor)}
	err := s.uow.Do(ctx, func(tx *db.Tx) error {
		q := sqlc.New(tx)
		inserted, err := q.ClaimIdempotencyKey(ctx, sqlc.ClaimIdempotencyKeyParams{
			UserID: user, Key: key, RequestHash: requestHash, ClaimedUntil: claim.until,
		})
		if err != nil {
			return errs.Wrap(err, "claim idempotency key")
		}
		if inserted == 1 {
			return nil
		}
		return claim.replayOrTakeOver(ctx, q, requestHash, now)
	})
	return claim, err
}

func (c *Claim) replayOrTakeOver(ctx context.Context, q *sqlc.Queries, requestHash []byte, now time.Time) error {
	row, err := q.GetIdempotencyKey(ctx, sqlc.GetIdempotencyKeyParams{UserID: c.user, Key: c.key})
	if errors.Is(err, pgx.ErrNoRows) {
		return inProgress()
	}
	if err != nil {
		return errs.Wrap(err, "read idempotency key")
	}
	if !bytes.Equal(row.RequestHash, requestHash) {
		return errs.New(errs.IdempotencyKeyReused, "the key was used for a different request")
	}
	if row.Status == sqlc.IdempotencyStatusCompleted {
		c.Stored = &Reply{Status: row.ResponseStatus.Int32, Body: row.ResponseBody}
		return nil
	}
	if row.ClaimedUntil.After(now) {
		return inProgress()
	}
	taken, err := q.TakeOverIdempotencyKey(ctx, sqlc.TakeOverIdempotencyKeyParams{
		UserID: c.user, Key: c.key, ClaimedUntil: c.until, LapsedClaim: row.ClaimedUntil,
	})
	if err != nil {
		return errs.Wrap(err, "take over idempotency key")
	}
	if taken == 0 {
		return inProgress()
	}
	return nil
}

func inProgress() error {
	return errs.NewCode(errs.Conflict, RequestInProgress, "the first request with this key is still running")
}

func (s *Store) Complete(ctx context.Context, claim Claim, reply Reply) error {
	_, err := sqlc.New(s.uow).CompleteIdempotencyKey(ctx, sqlc.CompleteIdempotencyKeyParams{
		UserID: claim.user, Key: claim.key, ClaimedUntil: claim.until,
		ResponseStatus: reply.Status, ResponseBody: reply.Body,
	})
	return errs.Wrap(err, "complete idempotency key")
}

func (s *Store) Release(ctx context.Context, claim Claim) error {
	_, err := sqlc.New(s.uow).ReleaseIdempotencyKey(ctx, sqlc.ReleaseIdempotencyKeyParams{
		UserID: claim.user, Key: claim.key, ClaimedUntil: claim.until,
	})
	return errs.Wrap(err, "release idempotency key")
}

func (s *Store) Sweep(ctx context.Context) (int64, error) {
	swept, err := sqlc.New(s.uow).SweepIdempotencyKeys(ctx, s.now().Add(-keepFor))
	return swept, errs.Wrap(err, "sweep idempotency keys")
}
