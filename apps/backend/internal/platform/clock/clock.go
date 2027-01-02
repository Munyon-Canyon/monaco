package clock

import (
	"context"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func Wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return errs.WrapCode(ctx.Err(), errs.Unavailable, errs.Unavailable, "wait")
	case <-time.After(d):
		return nil
	}
}
