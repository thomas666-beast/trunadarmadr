package peering

import (
	"encoding/json"
	"testing"
	"time"

	"trunadarmadr/internal/crypto"
)

var now = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

const (
	hostA = "trunadarmadr.james.com"
	hostB = "trunadarmadr.slash.com"
)

func mustKeys(t *testing.T) *crypto.NodeKeys {
	t.Helper()
	k, err := crypto.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func fullRecord(t *testing.T) (*Record, *crypto.NodeKeys, *crypto.NodeKeys) {
	t.Helper()
	ka, kb := mustKeys(t), mustKeys(t)
	req, err := NewRequest(hostA, hostB, ka, now, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := req.Accept(kb)
	if err != nil {
		t.Fatal(err)
	}
	return rec, ka, kb
}

func TestFullHandshakeDualSigned(t *testing.T) {
	rec, ka, kb := fullRecord(t)
	if err := rec.Validate(now, true); err != nil {
		t.Fatal(err)
	}
	sigB, err := rec.SignAs(RoleResponder, kb)
	if err != nil {
		t.Fatal(err)
	}
	sigA, err := rec.SignAs(RoleInitiator, ka)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.VerifyAs(RoleResponder, sigB) || !rec.VerifyAs(RoleInitiator, sigA) {
		t.Fatal("valid signatures rejected")
	}
}

func TestSignAsRejectsForeignKeys(t *testing.T) {
	rec, _, kb := fullRecord(t)
	if _, err := rec.SignAs(RoleInitiator, kb); err == nil {
		t.Fatal("signing with the wrong node's keys must fail")
	}
}

func TestTamperBreaksSignature(t *testing.T) {
	rec, ka, _ := fullRecord(t)
	sigA, _ := rec.SignAs(RoleInitiator, ka)
	evil := rec.clone()
	evil.ResponderEnc[0] ^= 0x01
	if evil.VerifyAs(RoleInitiator, sigA) {
		t.Fatal("signature still valid after record was changed")
	}
}

func TestCrossRoleSignatureRejected(t *testing.T) {
	rec, ka, _ := fullRecord(t)
	sigA, _ := rec.SignAs(RoleInitiator, ka)
	if rec.VerifyAs(RoleResponder, sigA) {
		t.Fatal("initiator signature accepted as responder")
	}
}

func TestHashChangesWithEveryField(t *testing.T) {
	rec, _, _ := fullRecord(t)
	base := string(rec.Hash())
	mutations := map[string]func(*Record){
		"version":  func(r *Record) { r.Version++ },
		"inithost": func(r *Record) { r.InitiatorHost += "x" },
		"resphost": func(r *Record) { r.ResponderHost += "x" },
		"initsign": func(r *Record) { r.InitiatorSign[0] ^= 1 },
		"initenc":  func(r *Record) { r.InitiatorEnc[0] ^= 1 },
		"respsign": func(r *Record) { r.ResponderSign[0] ^= 1 },
		"respenc":  func(r *Record) { r.ResponderEnc[0] ^= 1 },
		"created":  func(r *Record) { r.CreatedAt++ },
		"expires":  func(r *Record) { r.ExpiresAt++ },
		"nonce":    func(r *Record) { r.Nonce[0] ^= 1 },
	}
	for name, mutate := range mutations {
		c := rec.clone()
		mutate(c)
		if string(c.Hash()) == base {
			t.Errorf("changing %s did not change the hash", name)
		}
	}
}

func TestCanonicalLengthPrefixing(t *testing.T) {
	rec, _, _ := fullRecord(t)
	a, b := rec.clone(), rec.clone()
	a.InitiatorHost, a.ResponderHost = "ab", "c"
	b.InitiatorHost, b.ResponderHost = "a", "bc"
	if string(a.Hash()) == string(b.Hash()) {
		t.Fatal("field boundaries are ambiguous")
	}
}

func TestJSONRoundTripKeepsHash(t *testing.T) {
	rec, _, _ := fullRecord(t)
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	var back Record
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if string(back.Hash()) != string(rec.Hash()) {
		t.Fatal("hash changed after JSON round trip")
	}
}

func TestValidate(t *testing.T) {
	rec, ka, _ := fullRecord(t)

	if err := rec.Validate(now.Add(48*time.Hour), true); err == nil {
		t.Error("expired record accepted")
	}
	if err := rec.Validate(now.Add(-time.Hour), true); err == nil {
		t.Error("record from the future accepted")
	}
	if _, err := NewRequest(hostA, hostA, ka, now, time.Hour); err == nil {
		t.Error("self peering accepted")
	}
	short := rec.clone()
	short.InitiatorSign = short.InitiatorSign[:5]
	if err := short.Validate(now, true); err == nil {
		t.Error("short key accepted")
	}
	req, _ := NewRequest(hostA, hostB, ka, now, time.Hour)
	if err := req.Validate(now, true); err == nil {
		t.Error("incomplete record accepted as complete")
	}
	if err := req.Validate(now, false); err != nil {
		t.Errorf("valid request rejected: %v", err)
	}
}

func TestValidateRequestChecksOwnHost(t *testing.T) {
	ka := mustKeys(t)
	req, _ := NewRequest(hostA, hostB, ka, now, time.Hour)
	if err := req.ValidateRequest(hostB, now); err != nil {
		t.Fatal(err)
	}
	if err := req.ValidateRequest("trunadarmadr.other.com", now); err == nil {
		t.Fatal("request for another node accepted")
	}
}

func TestFingerprintMatchesCrypto(t *testing.T) {
	rec, ka, kb := fullRecord(t)
	if rec.Fingerprint(RoleInitiator) != crypto.Fingerprint(ka.SignPub, ka.EncPub) {
		t.Error("initiator fingerprint mismatch")
	}
	if rec.Fingerprint(RoleResponder) != crypto.Fingerprint(kb.SignPub, kb.EncPub) {
		t.Error("responder fingerprint mismatch")
	}
}

func TestNormalizeHost(t *testing.T) {
	good := map[string]string{
		"Trunadarmadr.James.com ": "trunadarmadr.james.com",
		"localhost:8443":          "localhost:8443",
	}
	for in, want := range good {
		got, err := NormalizeHost(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q err %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "https://a.com", "a.com/x", "a b.com", "-a.com", "a.com:99999x"} {
		if _, err := NormalizeHost(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}
