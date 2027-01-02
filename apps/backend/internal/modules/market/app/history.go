package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/monaco/monaco/apps/backend/internal/modules/market/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/market/store"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const day = 24 * time.Hour

type Prices struct{}

func (Prices) Latest(ctx context.Context, q db.Querier, assets []uuid.UUID) (map[uuid.UUID]contract.Price, error) {
	rows, err := store.New(q).ListLatestPrices(ctx, assets)
	if err != nil {
		return nil, errs.Wrap(err, "read latest prices")
	}
	latest := make(map[uuid.UUID]contract.Price, len(rows))
	for _, row := range rows {
		latest[row.AssetID] = contract.Price{MicrosPerShare: integer(row.Value), At: row.Ts}
	}
	return latest, nil
}

type History struct{ Now func() time.Time }

func (h History) Series(
	ctx context.Context, q db.Querier, subject contract.Subject, window contract.Range,
) ([]contract.Point, error) {
	now := h.Now()
	var from time.Time
	var bucket time.Duration
	switch window {
	case contract.Hour:
		from, bucket = now.Add(-time.Hour), time.Minute
	case contract.Day:
		from, bucket = now.Add(-day), 5*time.Minute
	case contract.Week:
		from, bucket = now.Add(-7*day), time.Hour
	case contract.Month:
		from, bucket = now.Add(-30*day), 4*time.Hour
	case contract.All:
		from, bucket = time.Unix(0, 0), day
	default:
		return nil, errs.New(errs.InvalidInput, "a chart range is 1H, 1D, 1W, 1M or ALL")
	}
	rows, err := store.New(q).ListSeries(ctx, store.ListSeriesParams{
		BucketWidth: pgtype.Interval{Microseconds: bucket.Microseconds(), Valid: true},
		SubjectKind: store.ValueSubject(subject.Kind), SubjectID: subject.ID, FromAt: from, ToAt: now,
	})
	if err != nil {
		return nil, errs.Wrap(err, "read series")
	}
	points := make([]contract.Point, len(rows))
	for i, row := range rows {
		points[i] = contract.Point{At: row.Ts, Micros: integer(row.Value)}
	}
	return points, nil
}

func (History) Append(ctx context.Context, tx *db.Tx, at time.Time, points []contract.CabalPoint) error {
	rows := store.InsertCabalPointsParams{Ts: at}
	for _, p := range points {
		rows.CabalIds = append(rows.CabalIds, p.CabalID)
		rows.PotValues = append(rows.PotValues, numeric(p.PotMicros))
		rows.TotalShares = append(rows.TotalShares, numeric(p.TotalShares))
		rows.CabalSeqs = append(rows.CabalSeqs, p.CabalSeq)
	}
	_, err := store.New(tx).InsertCabalPoints(ctx, rows)
	return errs.Wrap(err, "append cabal values")
}
