package testkit

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const closeTimeout = 5 * time.Second

var shared = sync.OnceValues(func() (*server, error) { //nolint:gochecknoglobals // one pool per test process
	return connect(context.Background())
})

func DB(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	s, err := shared()
	if err != nil {
		tb.Fatalf("testkit.DB: %v", err)
	}
	return s.reusedDB(tb)
}

func FreshDB(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	s, err := shared()
	if err != nil {
		tb.Fatalf("testkit.FreshDB: %v", err)
	}
	return s.freshDB(tb)
}

func (s *server) reusedDB(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	ctx := context.Background()
	d, err := s.take(ctx)
	if err != nil {
		tb.Fatalf("testkit.DB: %v", err)
	}
	pool, err := s.open(ctx, d.name, map[string]string{"role": appRole})
	if err != nil {
		tb.Fatalf("testkit.DB: %v", err)
	}
	tb.Cleanup(func() {
		if !closePool(tb, pool) {
			return
		}
		if err := d.clear(ctx); err != nil {
			tb.Errorf("testkit.DB: %v", err)
			return
		}
		s.give(d)
	})
	return pool
}

func (s *server) freshDB(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	ctx := context.Background()
	name, err := s.lease(ctx)
	if err != nil {
		tb.Fatalf("testkit.FreshDB: %v", err)
	}
	pool, err := s.open(ctx, name, nil)
	if err != nil {
		tb.Fatalf("testkit.FreshDB: %v", err)
	}
	tb.Cleanup(func() {
		closePool(tb, pool)
		if err := s.drop(ctx, name); err != nil {
			tb.Errorf("testkit.FreshDB: %v", err)
		}
	})
	return pool
}

func closePool(tb testing.TB, pool *pgxpool.Pool) bool {
	tb.Helper()
	closed := make(chan struct{})
	go func() {
		pool.Close()
		close(closed)
	}()
	select {
	case <-closed:
		return true
	case <-time.After(closeTimeout):
		tb.Errorf(
			"testkit: a connection is still in use %s after the test; close its rows or transaction",
			closeTimeout,
		)
		return false
	}
}

func (s *server) take(ctx context.Context) (*database, error) {
	s.mu.Lock()
	if last := len(s.idle) - 1; last >= 0 {
		d := s.idle[last]
		s.idle = s.idle[:last]
		s.mu.Unlock()
		return d, nil
	}
	s.mu.Unlock()
	return s.newDatabase(ctx)
}

func (s *server) give(d *database) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idle = append(s.idle, d)
}

func (s *server) count() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used++
	if s.used == s.size+1 {
		_, _ = fmt.Fprintf(
			s.warnings,
			"testkit: warning: this test process needs more than %d databases (GOMAXPROCS); "+
				"use testkit.DB instead of FreshDB, and call it after t.Parallel\n",
			s.size,
		)
	}
}
