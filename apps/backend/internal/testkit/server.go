package testkit

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	urlVar     = "MONACO_TEST_DATABASE_URL"
	defaultURL = "postgres://postgres:postgres@localhost:54323/postgres?sslmode=disable" //nolint:gosec // local throwaway Postgres
	namePrefix = "testkit_"
	appRole    = "testkit_app"
	maxConns   = 4
)

const grantAppRole = `
DO $$ BEGIN
  CREATE ROLE testkit_app NOLOGIN;
EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
END $$;
GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE ON ALL TABLES IN SCHEMA public TO testkit_app;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO testkit_app;
DO $$ DECLARE v regclass; BEGIN
  FOR v IN SELECT oid FROM pg_class WHERE relkind = 'm' AND relnamespace = 'public'::regnamespace LOOP
    EXECUTE format('ALTER MATERIALIZED VIEW %s OWNER TO testkit_app', v);
  END LOOP;
END $$;
`

const clearStatements = `
SELECT string_agg(format(CASE relkind
  WHEN 'r' THEN 'DELETE FROM %s'
  WHEN 'S' THEN 'ALTER SEQUENCE %s RESTART'
  ELSE 'DO $do$ BEGIN IF EXISTS (SELECT FROM %1$s) THEN REFRESH MATERIALIZED VIEW %1$s; END IF; END $do$'
END, oid::regclass), '; ' ORDER BY relkind = 'm')
FROM pg_class WHERE relkind IN ('r', 'S', 'm') AND relnamespace = 'public'::regnamespace`

type server struct {
	config   *pgxpool.Config
	admin    *pgxpool.Pool
	template string
	size     int
	warnings io.Writer

	lockMu sync.Mutex
	locks  *pgx.Conn

	mu       sync.Mutex
	idle     []*database
	nextSlot int
	used     int
}

type database struct {
	name     string
	cleaner  *pgx.Conn
	clearSQL string
}

func connect(ctx context.Context) (*server, error) {
	schema, err := readMigrations()
	if err != nil {
		return nil, err
	}
	schema = append(schema, grantAppRole)
	config, err := pgxpool.ParseConfig(cmp.Or(os.Getenv(urlVar), defaultURL))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", urlVar, err)
	}
	config.MaxConns = maxConns
	s := &server{
		config:   config,
		template: fmt.Sprintf("%s%.6x", namePrefix, sha256.Sum256([]byte(strings.Join(schema, "\n")))),
		size:     runtime.GOMAXPROCS(0),
		warnings: os.Stderr,
	}
	if s.locks, err = pgx.ConnectConfig(ctx, config.ConnConfig.Copy()); err != nil {
		return nil, fmt.Errorf("connect to the test Postgres (set %s): %w", urlVar, err)
	}
	if s.admin, err = pgxpool.NewWithConfig(ctx, config.Copy()); err != nil {
		_ = s.locks.Close(ctx)
		return nil, fmt.Errorf("connect to the test Postgres: %w", err)
	}
	if err := s.ensureTemplate(ctx, schema); err != nil {
		s.close(ctx)
		return nil, err
	}
	return s, nil
}

func (s *server) close(ctx context.Context) {
	s.admin.Close()
	_ = s.locks.Close(ctx)
}

func readMigrations() ([]string, error) {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "migrations")
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("find the migrations in %s: %w", dir, cmp.Or(err, os.ErrNotExist))
	}
	schema := make([]string, 0, len(files)+1)
	for _, file := range files {
		content, err := os.ReadFile(file) //nolint:gosec // the path comes from the module's own migrations folder
		if err != nil {
			return nil, fmt.Errorf("read the migrations: %w", err)
		}
		schema = append(schema, string(content))
	}
	return schema, nil
}

func (s *server) ensureTemplate(ctx context.Context, schema []string) error {
	building := s.template + "_build"
	if err := s.advisory(ctx, "pg_advisory_lock", building); err != nil {
		return err
	}
	var isBuilt bool
	if err := s.admin.QueryRow(
		ctx, `SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)`, s.template,
	).Scan(&isBuilt); err != nil {
		return fmt.Errorf("look up template %s: %w", s.template, err)
	}
	if !isBuilt {
		if err := s.buildTemplate(ctx, building, schema); err != nil {
			return fmt.Errorf("build template %s: %w", s.template, err)
		}
	}
	return s.advisory(ctx, "pg_advisory_unlock", building)
}

func (s *server) buildTemplate(ctx context.Context, building string, schema []string) error {
	if err := s.drop(ctx, building); err != nil {
		return err
	}
	if err := s.exec(ctx, `CREATE DATABASE `+building+` TEMPLATE template0`); err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, s.connConfig(building, nil))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	for _, migration := range schema {
		if _, err = conn.PgConn().Exec(ctx, migration).ReadAll(); err != nil {
			break
		}
	}
	if err := errors.Join(err, conn.Close(ctx)); err != nil {
		return fmt.Errorf("apply the migrations: %w", err)
	}
	if err := s.exec(ctx, `ALTER DATABASE `+building+` ALLOW_CONNECTIONS false`); err != nil {
		return err
	}
	return s.exec(ctx, `ALTER DATABASE `+building+` RENAME TO `+s.template)
}

func (s *server) lease(ctx context.Context) (string, error) {
	s.count()
	for {
		s.mu.Lock()
		s.nextSlot++
		name := fmt.Sprintf("%s_%d", s.template, s.nextSlot)
		s.mu.Unlock()
		isFree, err := s.tryLock(ctx, name)
		if err != nil {
			return "", err
		}
		if !isFree {
			continue
		}
		if err := s.drop(ctx, name); err != nil {
			return "", err
		}
		return name, s.exec(ctx, `CREATE DATABASE `+name+` TEMPLATE `+s.template)
	}
}

func (s *server) newDatabase(ctx context.Context) (*database, error) {
	name, err := s.lease(ctx)
	if err != nil {
		return nil, err
	}
	cleaner, err := pgx.ConnectConfig(ctx, s.connConfig(name, map[string]string{"session_replication_role": "replica"}))
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", name, err)
	}
	d := &database{name: name, cleaner: cleaner}
	if err := cleaner.QueryRow(ctx, clearStatements).Scan(&d.clearSQL); err != nil {
		return nil, fmt.Errorf("list the tables of %s: %w", name, err)
	}
	return d, d.clear(ctx)
}

func (d *database) clear(ctx context.Context) error {
	if _, err := d.cleaner.PgConn().Exec(ctx, d.clearSQL).ReadAll(); err != nil {
		return fmt.Errorf("clear %s: %w", d.name, err)
	}
	return nil
}

func (s *server) open(ctx context.Context, name string, params map[string]string) (*pgxpool.Pool, error) {
	config := s.config.Copy()
	config.ConnConfig = s.connConfig(name, params)
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", name, err)
	}
	return pool, nil
}

func (s *server) connConfig(name string, params map[string]string) *pgx.ConnConfig {
	config := s.config.ConnConfig.Copy()
	config.Database = name
	for key, value := range params {
		config.RuntimeParams[key] = value
	}
	return config
}

func (s *server) drop(ctx context.Context, name string) error {
	return s.exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
}

func (s *server) exec(ctx context.Context, statement string) error {
	if _, err := s.admin.Exec(ctx, statement); err != nil {
		return fmt.Errorf("%s: %w", statement, err)
	}
	return nil
}

func (s *server) advisory(ctx context.Context, function, name string) error {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	if _, err := s.locks.Exec(ctx, `SELECT `+function+`(hashtextextended($1, 0))`, name); err != nil {
		return fmt.Errorf("%s %s: %w", function, name, err)
	}
	return nil
}

func (s *server) tryLock(ctx context.Context, name string) (bool, error) {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	var isFree bool
	if err := s.locks.QueryRow(
		ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, name,
	).Scan(&isFree); err != nil {
		return false, fmt.Errorf("lock %s: %w", name, err)
	}
	return isFree, nil
}
