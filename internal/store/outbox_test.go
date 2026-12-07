package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func peerForTest(t *testing.T, s *Store) *Peer {
	t.Helper()
	ctx := context.Background()
	if err := s.PutPeer(ctx, &Peer{Hostname: "b.example", State: "active"}, ""); err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPeerByHost(ctx, "b.example")
	if err != nil || p == nil {
		t.Fatal("peer missing")
	}
	return p
}

func TestOutboxLifecycle(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "alice", "h", "user")
	p := peerForTest(t, s)

	m := &Message{UserID: u.ID, Folder: "sent", PeerID: &p.ID, From: "alice@a", To: "bob@b", Subject: "s", Body: "b", IsRead: true}
	if _, err := s.EnqueueOutbound(ctx, m, p.ID); err != nil {
		t.Fatal(err)
	}
	items, err := s.ClaimDueOutbox(ctx, 10, time.Minute)
	if err != nil || len(items) != 1 || items[0].Attempts != 1 || items[0].MessageID != m.ID {
		t.Fatalf("claim: %+v err %v", items, err)
	}
	if again, _ := s.ClaimDueOutbox(ctx, 10, time.Minute); len(again) != 0 {
		t.Fatal("leased item was claimed twice")
	}
	if err := s.RetryOutbox(ctx, items[0].ID, 0, "boom"); err != nil {
		t.Fatal(err)
	}
	items, _ = s.ClaimDueOutbox(ctx, 10, time.Minute)
	if len(items) != 1 || items[0].Attempts != 2 {
		t.Fatalf("retry claim: %+v", items)
	}
	if err := s.FinishOutbox(ctx, items[0].ID, "sent", ""); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.ClaimDueOutbox(ctx, 10, time.Minute); len(left) != 0 {
		t.Fatal("finished item still claimable")
	}
	status, _, attempts, err := s.OutboxStatus(ctx, u.ID, m.ID)
	if err != nil || status != "sent" || attempts != 2 {
		t.Fatalf("status %q attempts %d err %v", status, attempts, err)
	}
	if _, _, _, err := s.OutboxStatus(ctx, 9999, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user could see outbox status: %v", err)
	}
}

func TestDeliverInboundDedup(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "bob", "h", "user")
	p := peerForTest(t, s)

	mk := func() *Message {
		return &Message{UserID: u.ID, Folder: "inbox", PeerID: &p.ID, From: "alice@a", To: "bob@b", Subject: "s", Body: "b"}
	}
	dup, err := s.DeliverInbound(ctx, p.ID, "ext-1", mk())
	if err != nil || dup {
		t.Fatalf("first: dup=%v err=%v", dup, err)
	}
	dup, err = s.DeliverInbound(ctx, p.ID, "ext-1", mk())
	if err != nil || !dup {
		t.Fatalf("second: dup=%v err=%v", dup, err)
	}
	if list, _ := s.ListMessages(ctx, u.ID, "inbox", 10, 0); len(list) != 1 {
		t.Fatalf("inbox has %d messages", len(list))
	}
	if n, _ := s.CountInboundSince(ctx, p.ID, time.Now().Add(-time.Hour)); n != 1 {
		t.Fatalf("count = %d", n)
	}
	if seen, _ := s.SeenInbound(ctx, p.ID, "ext-1"); !seen {
		t.Fatal("message id not recorded")
	}
}
