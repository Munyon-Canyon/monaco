package app_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

const migration = "../../../../migrations/20270101000000_baseline.sql"

func newDatabase(t *testing.T) *db.UnitOfWork {
	t.Helper()
	admin := openDatabase(t, "pool_max_conns=1")
	name := "ledger_" + strings.ReplaceAll(newName(t, admin), "-", "")
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Log(err)
		}
	})
	uow := openDatabase(t, "pool_max_conns=8 dbname="+name)
	schema, err := os.ReadFile(migration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uow.Exec(t.Context(), string(schema), pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatal(err)
	}
	return uow
}

func newName(t *testing.T, q db.Querier) string {
	t.Helper()
	var name string
	if err := q.QueryRow(t.Context(), "SELECT gen_random_uuid()::text").Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func openDatabase(t *testing.T, dsn string) *db.UnitOfWork {
	t.Helper()
	uow, err := db.Open(t.Context(), dsn)
	if err != nil {
		t.Fatalf("these tests need a Postgres 16 named by PGHOST, PGPORT, PGUSER and PGPASSWORD: %v", err)
	}
	t.Cleanup(uow.Close)
	return uow
}
