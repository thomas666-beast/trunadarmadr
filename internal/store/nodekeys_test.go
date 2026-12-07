package store

import (
	"bytes"
	"context"
	"testing"

	"trunadarmadr/internal/crypto"
)

func freshStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	s := openTest(t)
	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNodeKeysCreateThenLoad(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)

	k1, created, err := s.LoadOrCreateNodeKeys(ctx, "pass")
	if err != nil || !created {
		t.Fatalf("first call: created=%v err=%v", created, err)
	}
	k2, created, err := s.LoadOrCreateNodeKeys(ctx, "pass")
	if err != nil || created {
		t.Fatalf("second call: created=%v err=%v", created, err)
	}
	if crypto.Fingerprint(k1.SignPub, k1.EncPub) != crypto.Fingerprint(k2.SignPub, k2.EncPub) {
		t.Fatal("keys changed between loads")
	}
}

func TestNodeKeysWrongPassphrase(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	if _, _, err := s.LoadOrCreateNodeKeys(ctx, "pass"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LoadOrCreateNodeKeys(ctx, "wrong"); err == nil {
		t.Fatal("wrong passphrase must fail")
	}
}

func TestNodeKeysPrivateNotStoredPlain(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	k, _, err := s.LoadOrCreateNodeKeys(ctx, "pass")
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := s.Pool.QueryRow(ctx, "SELECT sign_priv FROM node_keys").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(k.SignPriv)) {
		t.Fatal("private key stored in plaintext")
	}
}
