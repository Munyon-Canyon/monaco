package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
	"github.com/monaco/monaco/apps/backend/internal/platform/faultpoint"
)

type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type UnitOfWork struct {
	Querier
	pool *pgxpool.Pool
}

func Open(ctx context.Context, dsn string) (*UnitOfWork, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errs.Wrap(err, "open database pool")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errs.WrapCode(err, errs.Unavailable, errs.Unavailable, "reach database")
	}
	return New(pool), nil
}

func New(pool *pgxpool.Pool) *UnitOfWork { return &UnitOfWork{Querier: pool, pool: pool} }

func (u *UnitOfWork) Close() { u.pool.Close() }

func (u *UnitOfWork) Do(ctx context.Context, fn func(tx *Tx) error) error {
	if err := faultpoint.Alive(ctx); err != nil {
		return err
	}
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return errs.WrapCode(err, errs.Unavailable, errs.Unavailable, "begin transaction")
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(&Tx{Querier: tx}); err != nil {
		return err
	}
	if err := faultpoint.Hit(ctx, faultpoint.BeforeCommit); err != nil {
		return err
	}
	return errs.Wrap(tx.Commit(ctx), "commit transaction")
}

func ViolatedConstraint(err error) string {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok {
		return e.ConstraintName
	}
	return ""
}
