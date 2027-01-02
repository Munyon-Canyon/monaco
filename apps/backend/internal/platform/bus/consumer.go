package bus

import (
	"context"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/db/sqlc"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/events"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type Consumer struct {
	Name    string
	Events  []string
	deliver func(ctx context.Context, uow *db.UnitOfWork, event events.Envelope, attempt int32) error
}

func InTx(
	name string, handle func(ctx context.Context, tx *db.Tx, event events.Envelope) error, types ...string,
) Consumer {
	return Consumer{Name: name, Events: types, deliver: func(
		ctx context.Context, uow *db.UnitOfWork, event events.Envelope, attempt int32,
	) error {
		return uow.Do(ctx, func(tx *db.Tx) error {
			isFirst, err := recordDone(ctx, tx, name, event.ID, attempt)
			if err != nil || !isFirst {
				return err
			}
			return handle(ctx, tx, event)
		})
	}}
}

func HandlerFirst(
	name string, handle func(ctx context.Context, event events.Envelope) error, types ...string,
) Consumer {
	return Consumer{Name: name, Events: types, deliver: func(
		ctx context.Context, uow *db.UnitOfWork, event events.Envelope, attempt int32,
	) error {
		if err := handle(ctx, event); err != nil {
			return err
		}
		if err := faultpoint.Hit(ctx, faultpoint.AfterPublish); err != nil {
			return err
		}
		_, err := recordDone(ctx, uow, name, event.ID, attempt)
		return err
	}}
}

func recordDone(
	ctx context.Context, q db.Querier, consumer string, eventID uuid.UUID, attempt int32,
) (isFirst bool, err error) {
	inserted, err := sqlc.New(q).InsertDelivery(ctx, sqlc.InsertDeliveryParams{
		Consumer: consumer, EventID: eventID, Attempts: attempt,
	})
	return inserted == 1, errs.Wrap(err, "record delivery to "+consumer)
}
