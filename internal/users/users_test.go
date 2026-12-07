package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/store"
)

var ctx = context.Background()

func freshStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(ctx, config.TestDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHashVerify(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "correct horse battery") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword(h, "wrong password!") {
		t.Fatal("wrong password accepted")
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyMalformedHashes(t *testing.T) {
	for _, bad := range []string{
		"", "plain", "argon2id$v=19$m=65536,t=2,p=4$onlyfour",
		"argon2id$v=19$m=999999999,t=1,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5",
		"argon2id$v=19$m=8,t=0,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5",
		"argon2id$v=19$m=65536,t=2,p=4$!!!$!!!",
	} {
		if VerifyPassword(bad, "anything-long-enough") {
			t.Errorf("malformed hash accepted: %q", bad)
		}
	}
}

func TestNormalizeUsername(t *testing.T) {
	if got, err := NormalizeUsername("  Alice.Smith "); err != nil || got != "alice.smith" {
		t.Fatalf("got %q err %v", got, err)
	}
	for _, bad := range []string{"", ".alice", "a b", "al/ice", "a@b", strings.Repeat("a", 65)} {
		if _, err := NormalizeUsername(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestCreateAndAuthenticate(t *testing.T) {
	s := freshStore(t)

	u, err := Create(ctx, s, "Alice", "a-long-password", "user")
	if err != nil || u.Username != "alice" {
		t.Fatalf("create: %+v %v", u, err)
	}
	if _, err := Create(ctx, s, "alice", "another-long-password", "user"); !errors.Is(err, store.ErrUserExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := Create(ctx, s, "bob", "short", "user"); err == nil {
		t.Fatal("short password accepted")
	}
	if _, err := Create(ctx, s, "bob", "a-long-password", "root"); err == nil {
		t.Fatal("bad role accepted")
	}

	if got, err := Authenticate(ctx, s, "ALICE", "a-long-password"); err != nil || got.ID != u.ID {
		t.Fatalf("valid login failed: %v", err)
	}
	if _, err := Authenticate(ctx, s, "alice", "wrong-password-x"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := Authenticate(ctx, s, "nobody", "a-long-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user: %v", err)
	}
	if _, err := Authenticate(ctx, s, "bad name!", "a-long-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("invalid username: %v", err)
	}

	if err := s.SetUserActive(ctx, u.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Authenticate(ctx, s, "alice", "a-long-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled user could log in: %v", err)
	}
}
