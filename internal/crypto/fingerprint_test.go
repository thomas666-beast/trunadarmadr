package crypto

import "testing"

func TestFingerprintRawMatches(t *testing.T) {
	k, _ := Generate()
	if FingerprintRaw(k.SignPub, k.EncPub.Bytes()) != Fingerprint(k.SignPub, k.EncPub) {
		t.Fatal("raw and typed fingerprints differ")
	}
}
