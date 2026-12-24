// Package testdb protects disposable PostgreSQL integration databases.
package testdb

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

// CleanupContext starts a new deadline at teardown, independent of the test's work.
func CleanupContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func Require(t *testing.T, p *pgxpool.Pool, demo bool) {
	t.Helper()
	var actual string
	if err := p.QueryRow(t.Context(), "SELECT current_database()").Scan(&actual); err != nil {
		t.Fatal("cannot verify disposable database")
	}
	suffix := "_test"
	if demo {
		suffix = "_demo"
	}
	if !strings.HasSuffix(actual, suffix) {
		t.Fatalf("refusing writes outside a dedicated %s database", suffix)
	}
	if raw := os.Getenv("DATABASE_URL"); raw != "" {
		cfg, err := pgxpool.ParseConfig(raw)
		if err != nil || cfg.ConnConfig.Database == actual {
			t.Fatal("test database must be distinct from DATABASE_URL")
		}
	}
	// A separate connection keeps the lock through deferred cleanup and pool close.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	lock, err := pgx.ConnectConfig(ctx, p.Config().ConnConfig)
	if err != nil {
		t.Fatal("test lock unavailable")
	}
	t.Cleanup(func() {
		cleanup, stop := CleanupContext()
		defer stop()
		if err := lock.Close(cleanup); err != nil {
			t.Error(err)
		}
	})
	if _, err = lock.Exec(ctx, "SELECT pg_advisory_lock(61343,1)"); err != nil {
		t.Fatal("cannot lock disposable database")
	}
}
