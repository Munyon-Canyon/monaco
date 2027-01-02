package testkit

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const seedEveryKindOfRow = `
WITH person AS (
  INSERT INTO users (privy_user_id) VALUES ('did:test:1') RETURNING id
), pot AS (
  INSERT INTO cabals (name, creator_id, join_code, join_mode, voter_mode, threshold, proposal_expiry_seconds)
  SELECT 'Testers', id, 'ABCDEFGH', 'open', 'all', 'majority', 3600 FROM person RETURNING id
), point AS (
  INSERT INTO value_points (subject_kind, subject_id, ts, value, total_shares, cabal_seq)
  SELECT 'cabal', id, now(), 100, 100, 1 FROM pot
), issued AS (
  INSERT INTO balances (owner_kind, owner_id, account, asset, amount)
  SELECT 'cabal', id, 'issued', 'shares:' || id, -100 FROM pot
), op AS (
  INSERT INTO money_ops (kind, status, request_key, user_id, asset, amount)
  SELECT 'deposit', 'credited', 'deposit-1', id, 'usdc', 100 FROM person RETURNING id
)
INSERT INTO ledger_txns (op_id, kind) SELECT id, 'deposit' FROM op;

INSERT INTO ledger_entries (txn_id, owner_kind, owner_id, account, asset, amount)
SELECT txn.id, 'user', users.id, side.account, 'usdc', side.amount
FROM ledger_txns txn, users, (VALUES ('wallet'::ledger_account, 100), ('external', -100)) AS side (account, amount);

INSERT INTO balances (owner_kind, owner_id, account, asset, amount)
SELECT owner_kind, owner_id, account, asset, amount FROM ledger_entries;

UPDATE ledger_txns SET applied = true`

func TestNextTestGetsTheSameDatabaseEmpty(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	var names []string
	inOrder(t, 3, func(t *testing.T) {
		t.Helper()
		pool := s.reusedDB(t)
		names = append(names, queryOne[string](t, pool, `SELECT current_database()`))
		requireEmptyThenSeed(t, pool)
	})
	if names[0] != names[1] || names[1] != names[2] {
		t.Fatalf("sequential tests used %v, want one reused database", names)
	}
}

func TestLedgerStaysAppendOnlyForTests(t *testing.T) {
	t.Parallel()
	pool := DB(t)
	exec(t, pool, seedEveryKindOfRow)
	for _, statement := range []string{
		`DELETE FROM ledger_entries`,
		`UPDATE ledger_entries SET amount = 1`,
		`TRUNCATE ledger_txns CASCADE`,
		`SET session_replication_role = replica`,
		`ALTER TABLE ledger_entries DISABLE TRIGGER ALL`,
		`CREATE TABLE leaked (id int)`,
	} {
		if _, err := pool.Exec(t.Context(), statement); err == nil {
			t.Errorf("%s succeeded, want it refused", statement)
		}
	}
	if got := queryOne[int](t, pool, `SELECT count(*) FROM ledger_entries`); got != 2 {
		t.Errorf("ledger_entries has %d rows, want 2", got)
	}
}

func TestUnbalancedLedgerIsRefusedAfterReuse(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	inOrder(t, 2, func(t *testing.T) {
		t.Helper()
		pool := s.reusedDB(t)
		exec(t, pool, seedEveryKindOfRow)
		_, err := pool.Exec(t.Context(), `
			WITH op AS (
			  INSERT INTO money_ops (kind, status, request_key, user_id, asset, amount)
			  SELECT 'deposit', 'credited', 'deposit-2', id, 'usdc', 100 FROM users RETURNING id
			)
			INSERT INTO ledger_txns (op_id, kind) SELECT id, 'deposit' FROM op`)
		if err == nil || !strings.Contains(err.Error(), "has no entries") {
			t.Errorf("a ledger transaction with no entries got %v, want it refused for having none", err)
		}
	})
}

func TestClearRestartsSequences(t *testing.T) {
	t.Parallel()
	pool := FreshDB(t)
	exec(t, pool, `CREATE TABLE counted (id bigint GENERATED ALWAYS AS IDENTITY (START WITH 7), note text)`)
	clearSQL := queryOne[string](t, pool, clearStatements)
	for range 2 {
		if got := queryOne[int](t, pool, `INSERT INTO counted (note) VALUES ('a') RETURNING id`); got != 7 {
			t.Errorf("first id is %d, want 7", got)
		}
		exec(t, pool, `SET session_replication_role = replica; `+clearSQL)
	}
}

func TestFreshDBIsDroppedAfterTheTest(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	var name string
	inOrder(t, 1, func(t *testing.T) {
		t.Helper()
		pool := s.freshDB(t)
		name = queryOne[string](t, pool, `SELECT current_database()`)
		exec(t, pool, `CREATE TABLE extra (id int)`)
		requireEmptyThenSeed(t, pool)
	})
	if queryOne[bool](t, s.admin, `SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)`, name) {
		t.Errorf("%s still exists after its test", name)
	}
}

func TestTooManyDatabasesWarnsAndPasses(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.size = 2
	var warnings bytes.Buffer
	s.warnings = &warnings
	s.reusedDB(t)
	s.freshDB(t)
	if warnings.Len() > 0 {
		t.Fatalf("warned at the pool size: %s", warnings.String())
	}
	s.reusedDB(t)
	s.reusedDB(t)
	if got := bytes.Count(warnings.Bytes(), []byte("testkit: warning:")); got != 1 {
		t.Errorf("got %d warnings, want 1: %s", got, warnings.String())
	}
}

func newServer(t *testing.T) *server {
	t.Helper()
	s, err := connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, d := range s.idle {
			_ = d.cleaner.Close(context.Background())
		}
		s.close(context.Background())
	})
	return s
}

func inOrder(t *testing.T, times int, run func(t *testing.T)) {
	t.Helper()
	for i := range times {
		t.Run(strconv.Itoa(i), run)
	}
}

func requireEmptyThenSeed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	requireEmpty(t, pool)
	exec(t, pool, seedEveryKindOfRow)
	exec(t, pool, `REFRESH MATERIALIZED VIEW CONCURRENTLY leaderboard`)
	if queryOne[int](t, pool, `SELECT count(*) FROM leaderboard`) == 0 {
		t.Error("the seed left the leaderboard empty, so this test cannot see it leak")
	}
}

func requireEmpty(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(t.Context(),
		`SELECT oid::regclass::text FROM pg_class
		 WHERE relkind IN ('r', 'm') AND relnamespace = 'public'::regnamespace`)
	if err != nil {
		t.Fatal(err)
	}
	relations, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(relations) == 0 {
		t.Fatal("found no tables, want the whole baseline")
	}
	for _, relation := range relations {
		if got := queryOne[int](t, pool, `SELECT count(*) FROM `+relation); got != 0 {
			t.Errorf("%s starts with %d rows, want 0", relation, got)
		}
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, statement string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), statement, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatal(err)
	}
}

func queryOne[T any](t *testing.T, pool *pgxpool.Pool, query string, args ...any) T {
	t.Helper()
	var value T
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
