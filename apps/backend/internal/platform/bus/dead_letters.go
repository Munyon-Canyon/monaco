package bus

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const maxListed = 1000

type DeadLetter struct {
	Consumer string
	EventID  uuid.UUID
	IsOpen   bool
	Attempts int32
	Error    string
	DeadAt   time.Time
}

func ListDead(ctx context.Context, q db.Querier) ([]DeadLetter, error) {
	rows, err := sqlc.New(q).ListDeadDeliveries(ctx, sqlc.ListDeadDeliveriesParams{MaxRows: maxListed})
	letters := make([]DeadLetter, 0, len(rows))
	for _, row := range rows {
		letters = append(letters, letterOf(row))
	}
	return letters, errs.Wrap(err, "list dead deliveries")
}

func FindDead(ctx context.Context, q db.Querier, consumer string, eventID uuid.UUID) (DeadLetter, error) {
	row, err := sqlc.New(q).GetDelivery(ctx, sqlc.GetDeliveryParams{Consumer: consumer, EventID: eventID})
	if errors.Is(err, pgx.ErrNoRows) {
		return DeadLetter{}, errs.New(errs.NotFound, "no such delivery")
	}
	return letterOf(row), errs.Wrap(err, "read delivery")
}

func Redrive(ctx context.Context, tx *db.Tx, consumer string, eventID uuid.UUID) (wasOpen bool, err error) {
	if err := sqlc.New(tx).LockPublishing(ctx); err != nil {
		return false, errs.Wrap(err, "lock publishing")
	}
	done, err := sqlc.New(tx).DeleteDeadDelivery(ctx, sqlc.DeleteDeadDeliveryParams{
		Consumer: consumer, EventID: eventID,
	})
	return done == 1, errs.Wrap(err, "redrive dead delivery")
}

func Discard(ctx context.Context, tx *db.Tx, consumer string, eventID uuid.UUID) (wasOpen bool, err error) {
	done, err := sqlc.New(tx).DiscardDeadDelivery(ctx, sqlc.DiscardDeadDeliveryParams{
		Consumer: consumer, EventID: eventID,
	})
	return done == 1, errs.Wrap(err, "discard dead delivery")
}

func letterOf(row sqlc.EventDelivery) DeadLetter {
	return DeadLetter{
		Consumer: row.Consumer, EventID: row.EventID, IsOpen: row.Status == sqlc.DeliveryStatusDead,
		Attempts: row.Attempts, Error: row.Error.String, DeadAt: row.DeadAt.Time,
	}
}
