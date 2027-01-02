package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ops/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ops/domain"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
)

type DeadLetter struct {
	ID       domain.DeadLetterID
	IsOpen   bool
	Attempts int32
	Error    string
	DeadAt   time.Time
}

type DeadLetters interface {
	ListOpen(ctx context.Context, q db.Querier) ([]DeadLetter, error)
	Find(ctx context.Context, q db.Querier, id domain.DeadLetterID) (DeadLetter, error)
	Redrive(ctx context.Context, tx *db.Tx, id domain.DeadLetterID) (wasOpen bool, err error)
	Discard(ctx context.Context, tx *db.Tx, id domain.DeadLetterID) (wasOpen bool, err error)
}

type DeadLetterOrder struct {
	AdminID uuid.UUID
	ID      domain.DeadLetterID
	Reason  string
}

func (a App) RedriveDeadLetter(ctx context.Context, order DeadLetterOrder) error {
	return a.close(ctx, order, "dead_letter_redrive", a.DeadLetters.Redrive)
}

func (a App) DiscardDeadLetter(ctx context.Context, order DeadLetterOrder) error {
	return a.close(ctx, order, "dead_letter_discard", a.DeadLetters.Discard)
}

func (a App) close(
	ctx context.Context, order DeadLetterOrder, action string,
	run func(ctx context.Context, tx *db.Tx, id domain.DeadLetterID) (bool, error),
) error {
	return a.UoW.Do(ctx, func(tx *db.Tx) error {
		reason, err := a.authorize(ctx, tx, order.AdminID, order.Reason)
		if err != nil {
			return err
		}
		letter, err := a.DeadLetters.Find(ctx, tx, order.ID)
		if err != nil {
			return errs.Wrap(err, "find dead letter")
		}
		if !letter.IsOpen {
			return notOpen()
		}
		before, err := json.Marshal(map[string]any{"error": letter.Error, "attempts": letter.Attempts})
		if err != nil {
			return errs.Wrap(err, "encode dead letter")
		}
		if err := record(ctx, tx, order.AdminID, events.AdminAction{
			Action: action, TargetType: "dead_letter", TargetID: order.ID.String(), Reason: reason, Before: before,
		}); err != nil {
			return err
		}
		wasOpen, err := run(ctx, tx, order.ID)
		if err == nil && !wasOpen {
			return notOpen()
		}
		return errs.Wrap(err, action)
	})
}

type DeadLetterWatch struct {
	UoW         *db.UnitOfWork
	DeadLetters DeadLetters
	Log         *slog.Logger
	reported    map[domain.DeadLetterID]time.Time
}

func (w *DeadLetterWatch) RecordDeadLetter(ctx context.Context) error {
	letters, err := w.DeadLetters.ListOpen(ctx, w.UoW)
	if err != nil {
		return errs.Wrap(err, "list dead letters")
	}
	open := make(map[domain.DeadLetterID]time.Time, len(letters))
	for _, letter := range letters {
		open[letter.ID] = letter.DeadAt
		if at, isReported := w.reported[letter.ID]; isReported && at.Equal(letter.DeadAt) {
			continue
		}
		w.Log.ErrorContext(ctx, "dead letter",
			slog.String("dead_letter_id", letter.ID.String()),
			slog.String("consumer", letter.ID.Consumer),
			slog.String("event_id", letter.ID.EventID.String()),
			slog.String("error", letter.Error),
		)
	}
	w.reported = open
	return nil
}

func notOpen() error {
	return errs.NewCode(errs.Conflict, contract.DeadLetterNotOpen, "the delivery is not dead")
}
