package store

import (
	"context"
	"errors"
	"testing"
)

func TestPutPeerStateGuard(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)

	p := &Peer{Hostname: "a.example.com", State: "incoming_pending", Role: "responder"}
	if err := s.PutPeer(ctx, p, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.PutPeer(ctx, p, ""); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("duplicate insert: got %v", err)
	}
	p.State = "awaiting_confirm"
	if err := s.PutPeer(ctx, p, "active"); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("update from wrong state: got %v", err)
	}
	if err := s.PutPeer(ctx, p, "incoming_pending"); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPeerByHost(ctx, "a.example.com")
	if err != nil || got == nil || got.State != "awaiting_confirm" {
		t.Fatalf("got %+v err %v", got, err)
	}
	none, err := s.GetPeerByHost(ctx, "nobody.example.com")
	if err != nil || none != nil {
		t.Fatalf("missing peer should be nil,nil; got %v %v", none, err)
	}
}

func TestAuditInsert(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	if err := s.Audit(ctx, "admin", "test", "", "detail"); err != nil {
		t.Fatal(err)
	}
	var n int
	s.Pool.QueryRow(ctx, "SELECT count(*) FROM audit_log").Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
}
