package db

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Leadership struct{ conn *pgx.Conn }

func (u *UnitOfWork) TryLead(ctx context.Context, name string) (lead Leadership, isLeader bool, err error) {
	conn, err := pgx.ConnectConfig(ctx, u.pool.Config().ConnConfig)
	if err != nil {
		return Leadership{}, false, errs.WrapCode(err, errs.Unavailable, errs.Unavailable, "connect to lead "+name)
	}
	lead = Leadership{conn}
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('leader:' || $1::text, 0))`, name).
		Scan(&isLeader)
	if err != nil || !isLeader {
		lead.Release(ctx)
	}
	return lead, isLeader, errs.Wrap(err, "take the lead of "+name)
}

func (l Leadership) Check(ctx context.Context) error {
	return errs.Wrap(l.conn.Ping(ctx), "check the leader connection")
}

func (l Leadership) Release(ctx context.Context) { _ = l.conn.Close(context.WithoutCancel(ctx)) }
