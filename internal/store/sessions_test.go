package store

import (
	"context"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "alice", "h", "user")
	h1, h2, h3 := []byte("hash-one"), []byte("hash-two"), []byte("hash-three")

	if err := s.CreateSession(ctx, h1, u.ID, "csrf1", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sess, user, err := s.GetSession(ctx, h1)
	if err != nil || sess == nil || user == nil || sess.CSRF != "csrf1" || user.ID != u.ID {
		t.Fatalf("valid session: %+v %+v %v", sess, user, err)
	}
	if sess, _, _ := s.GetSession(ctx, []byte("unknown")); sess != nil {
		t.Fatal("unknown token accepted")
	}

	s.CreateSession(ctx, h2, u.ID, "csrf2", time.Now().Add(-time.Minute))
	if sess, _, _ := s.GetSession(ctx, h2); sess != nil {
		t.Fatal("expired session accepted")
	}
	if n, _ := s.PurgeExpiredSessions(ctx); n != 1 {
		t.Fatalf("purged %d, want 1", n)
	}

	s.SetUserActive(ctx, u.ID, false)
	if sess, _, _ := s.GetSession(ctx, h1); sess != nil {
		t.Fatal("session of a disabled user accepted")
	}
	s.SetUserActive(ctx, u.ID, true)
	if sess, _, _ := s.GetSession(ctx, h1); sess == nil {
		t.Fatal("session should work again after re-enabling")
	}

	s.DeleteSession(ctx, h1)
	if sess, _, _ := s.GetSession(ctx, h1); sess != nil {
		t.Fatal("deleted session still valid")
	}
	s.CreateSession(ctx, h3, u.ID, "c3", time.Now().Add(time.Hour))
	s.DeleteUserSessions(ctx, u.ID)
	if sess, _, _ := s.GetSession(ctx, h3); sess != nil {
		t.Fatal("DeleteUserSessions left a session")
	}
}
