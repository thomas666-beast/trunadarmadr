package crypto

import (
	"bytes"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	b, _ := Generate()
	msg := []byte("hello from A")
	aad := []byte("peering-record-hash")

	sealed, err := Seal(b.EncPub, msg, aad)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(b.EncPriv, sealed, aad)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %q want %q", got, msg)
	}
}

func TestOpenWrongAADFails(t *testing.T) {
	b, _ := Generate()
	sealed, _ := Seal(b.EncPub, []byte("x"), []byte("record-1"))
	if _, err := Open(b.EncPriv, sealed, []byte("record-2")); err == nil {
		t.Fatal("expected failure with different AAD")
	}
}

func TestOpenWrongKeyFails(t *testing.T) {
	b, _ := Generate()
	c, _ := Generate()
	sealed, _ := Seal(b.EncPub, []byte("x"), nil)
	if _, err := Open(c.EncPriv, sealed, nil); err == nil {
		t.Fatal("expected failure with wrong key")
	}
}

func TestTamperedCiphertextFails(t *testing.T) {
	b, _ := Generate()
	sealed, _ := Seal(b.EncPub, []byte("x"), nil)
	sealed[len(sealed)-1] ^= 0xFF
	if _, err := Open(b.EncPriv, sealed, nil); err == nil {
		t.Fatal("expected failure on tampered data")
	}
}

func TestSignVerify(t *testing.T) {
	a, _ := Generate()
	data := []byte("peering record")
	sig := Sign(a.SignPriv, data)
	if !Verify(a.SignPub, data, sig) {
		t.Fatal("valid signature rejected")
	}
	if Verify(a.SignPub, []byte("changed"), sig) {
		t.Fatal("signature accepted for different data")
	}
}

func TestFingerprintStable(t *testing.T) {
	a, _ := Generate()
	f1 := Fingerprint(a.SignPub, a.EncPub)
	f2 := Fingerprint(a.SignPub, a.EncPub)
	if f1 != f2 || len(f1) != 32 {
		t.Fatalf("bad fingerprint %q", f1)
	}
}
