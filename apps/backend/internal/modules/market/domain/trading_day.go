package domain

import (
	"time"
	_ "time/tzdata" //nolint:revive // the production image may hold no time zones

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TradingDayStart(at time.Time) (time.Time, error) {
	eastern, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.Time{}, errs.Wrap(err, "load US Eastern time")
	}
	year, month, day := at.In(eastern).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, eastern), nil
}
