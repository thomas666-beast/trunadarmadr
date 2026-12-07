package envelope

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"trunadarmadr/internal/crypto"
)

var hash = bytes.Repeat([]byte{1}, 32)

func keys(t *testing.T) *crypto.NodeKeys {
	t.Helper()
	k, err := crypto.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func sample(t *testing.T, s, r *crypto.NodeKeys) *Envelope {
	t.Helper()
	e, err := Build(s, r.EncPub, hash, uuid.NewString(),
		&Payload{From: "a@x", To: "b@y", Subject: "hi", Body: "body"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRoundTrip(t *testing.T) {
	s, r := keys(t), keys(t)
	e := sample(t, s, r)
	if !e.VerifySig(s.SignPub) {
		t.Fatal("valid signature rejected")
	}
	p, err := e.Open(r)
	if err != nil || p.Subject != "hi" || p.Body != "body" || p.From != "a@x" || p.To != "b@y" {
		t.Fatalf("open: %+v %v", p, err)
	}
}

func TestHeaderTamperingBreaksSignature(t *testing.T) {
	s, r := keys(t), keys(t)
	mutations := map[string]func(*Envelope){
		"message id":  func(e *Envelope) { e.MessageID = uuid.NewString() },
		"sent at":     func(e *Envelope) { e.SentAt++ },
		"record hash": func(e *Envelope) { e.RecordHash[0] ^= 1 },
		"sealed":      func(e *Envelope) { e.Sealed[len(e.Sealed)-1] ^= 1 },
	}
	for name, mutate := range mutations {
		e := sample(t, s, r)
		mutate(e)
		if e.VerifySig(s.SignPub) {
			t.Errorf("tampering with %s not detected", name)
		}
	}
}

func TestWrongKeys(t *testing.T) {
	s, r, other := keys(t), keys(t), keys(t)
	e := sample(t, s, r)
	if e.VerifySig(other.SignPub) {
		t.Fatal("signature accepted under another node's key")
	}
	if _, err := e.Open(other); err == nil {
		t.Fatal("another node could decrypt")
	}
}

func TestRecordHashIsBoundIntoEncryption(t *testing.T) {
	s, r := keys(t), keys(t)
	e := sample(t, s, r)
	e.RecordHash = bytes.Repeat([]byte{2}, 32)
	e.Sig = crypto.Sign(s.SignPriv, e.signInput())
	if !e.VerifySig(s.SignPub) {
		t.Fatal("test setup: re-signed envelope should verify")
	}
	if _, err := e.Open(r); err == nil {
		t.Fatal("envelope moved to another peering record must not decrypt")
	}
}

func TestCheck(t *testing.T) {
	s, r := keys(t), keys(t)
	bad := map[string]func(*Envelope){
		"version":    func(e *Envelope) { e.Version = 9 },
		"short hash": func(e *Envelope) { e.RecordHash = e.RecordHash[:5] },
		"bad id":     func(e *Envelope) { e.MessageID = "not-a-uuid" },
		"upper id":   func(e *Envelope) { e.MessageID = strings.ToUpper(e.MessageID) },
		"short sig":  func(e *Envelope) { e.Sig = e.Sig[:10] },
		"tiny body":  func(e *Envelope) { e.Sealed = e.Sealed[:20] },
	}
	for name, mutate := range bad {
		e := sample(t, s, r)
		mutate(e)
		if err := e.Check(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestTooLarge(t *testing.T) {
	s, r := keys(t), keys(t)
	_, err := Build(s, r.EncPub, hash, uuid.NewString(),
		&Payload{From: "a@x", To: "b@y", Body: strings.Repeat("a", MaxPayloadBytes)}, time.Now())
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}
