package peering

import (
	"bytes"
	"testing"
	"time"
)

func TestRequestSignature(t *testing.T) {
	ka := mustKeys(t)
	req, _ := NewRequest(hostA, hostB, ka, now, time.Hour)
	sig, err := req.SignRequest(ka)
	if err != nil || !req.VerifyRequest(sig) {
		t.Fatalf("valid request signature rejected: %v", err)
	}
	req.Nonce[0] ^= 1
	if req.VerifyRequest(sig) {
		t.Fatal("tampered request accepted")
	}
	if _, err := req.SignRequest(mustKeys(t)); err == nil {
		t.Fatal("signing with foreign keys must fail")
	}
}

func TestRequestSigNotUsableAsFinalSig(t *testing.T) {
	rec, ka, _ := fullRecord(t)
	reqSig, _ := rec.RequestPart().SignRequest(ka)
	if rec.VerifyAs(RoleInitiator, reqSig) {
		t.Fatal("request signature accepted as final signature")
	}
}

func TestRequestPartMatchesOriginal(t *testing.T) {
	ka, kb := mustKeys(t), mustKeys(t)
	req, _ := NewRequest(hostA, hostB, ka, now, time.Hour)
	rec, _ := req.Accept(kb)
	if !bytes.Equal(rec.RequestPart().Canonical(), req.Canonical()) {
		t.Fatal("request part differs from original request")
	}
}

func TestRevokeSignature(t *testing.T) {
	rec, ka, kb := fullRecord(t)
	at := now.Unix()
	sig := rec.SignRevoke(ka, at)
	if !rec.VerifyRevoke(RoleInitiator, at, sig) {
		t.Fatal("valid revoke rejected")
	}
	if rec.VerifyRevoke(RoleResponder, at, sig) {
		t.Fatal("revoke accepted under the wrong role")
	}
	if rec.VerifyRevoke(RoleInitiator, at+1, sig) {
		t.Fatal("revoke accepted with a different timestamp")
	}
	if rec.VerifyRevoke(RoleInitiator, at, rec.SignRevoke(kb, at)) {
		t.Fatal("revoke signed by the other node accepted")
	}
}
