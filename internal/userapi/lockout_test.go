package userapi

import (
	"net/http/httptest"
	"testing"
	"time"
)

func failN(s *Server, name, ip string, n int) {
	for i := 0; i < n; i++ {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = ip + ":1"
		s.recordFailure(r, name, ip)
	}
}

func TestLockoutIsPerUserAndIP(t *testing.T) {
	s, _ := setup(t)
	failN(s, "alice", "203.0.113.1", 5)
	if s.lockWait("alice", "203.0.113.1") == 0 {
		t.Fatal("same user and IP should be locked")
	}
	if s.lockWait("alice", "203.0.113.2") != 0 {
		t.Fatal("same user from another IP must not be locked")
	}
	if s.lockWait("bob", "203.0.113.1") != 0 {
		t.Fatal("another user from the same IP must not be locked")
	}
}

func TestRetryAfterCountsDown(t *testing.T) {
	s, _ := setup(t)
	now := time.Now()
	s.pairFails.now = func() time.Time { return now }
	failN(s, "alice", "203.0.113.1", 5)
	if got := s.lockWait("alice", "203.0.113.1"); got != 900 {
		t.Fatalf("got %d, want 900", got)
	}
	now = now.Add(10 * time.Minute)
	if got := s.lockWait("alice", "203.0.113.1"); got != 300 {
		t.Fatalf("got %d, want 300", got)
	}
	now = now.Add(5*time.Minute + time.Second)
	if got := s.lockWait("alice", "203.0.113.1"); got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
}

func TestDistributedGuessingHitsUserBackstop(t *testing.T) {
	s, _ := setup(t)
	for i := 0; i < 50; i++ {
		failN(s, "alice", "198.51.100."+string(rune('0'+i%10))+string(rune('0'+i/10)), 1)
	}
	if s.lockWait("alice", "192.0.2.77") == 0 {
		t.Fatal("per-user backstop should lock alice from every IP")
	}
}
