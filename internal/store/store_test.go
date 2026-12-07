package store

import (
	"context"
	"testing"
)

func TestConnect(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	var db string
	if err := s.Pool.QueryRow(ctx, "SELECT current_database()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != "trunadarmadr_test" {
		t.Fatalf("connected to %q, want trunadarmadr_test", db)
	}
}
