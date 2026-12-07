package crypto

import (
	"bytes"
	"testing"
)

func TestProtectUnprotect(t *testing.T) {
	blob, err := Protect("secret", []byte("private-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unprotect("secret", blob)
	if err != nil || !bytes.Equal(got, []byte("private-bytes")) {
		t.Fatalf("roundtrip failed: %v", err)
	}
}

func TestUnprotectWrongPassphrase(t *testing.T) {
	blob, _ := Protect("secret", []byte("x"))
	if _, err := Unprotect("other", blob); err == nil {
		t.Fatal("wrong passphrase must fail")
	}
}

func TestFromPrivateBytesRoundTrip(t *testing.T) {
	k, _ := Generate()
	s, e := k.PrivateBytes()
	k2, err := FromPrivateBytes(s, e)
	if err != nil {
		t.Fatal(err)
	}
	if Fingerprint(k.SignPub, k.EncPub) != Fingerprint(k2.SignPub, k2.EncPub) {
		t.Fatal("fingerprint changed after reload")
	}
}
