package store

import (
	"context"
	"testing"

	"trunadarmadr/internal/config"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), config.TestDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestMigrateCreatesTables(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"node_keys", "peers", "users", "messages", "outbox", "audit_log"} {
		var ok bool
		err := s.Pool.QueryRow(ctx,
			"SELECT to_regclass('public.'||$1) IS NOT NULL", table).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("table %s missing (err=%v)", table, err)
		}
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Migrate(ctx); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	var n int
	s.Pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n)
	if n != countMigrations() {
		t.Fatalf("expected %d applied migrations, got %d", countMigrations(), n)
	}
}

func TestPeerStateConstraint(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	s.Reset(ctx)
	s.Migrate(ctx)
	_, err := s.Pool.Exec(ctx, "INSERT INTO peers (hostname, state) VALUES ('x.com','bogus')")
	if err == nil {
		t.Fatal("invalid state should be rejected")
	}
}
