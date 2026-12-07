package crypto

import (
	"crypto/sha256"
	"fmt"
)

// FingerprintRaw matches Fingerprint but takes raw public key bytes.
func FingerprintRaw(sign, enc []byte) string {
	h := sha256.Sum256(append(append([]byte{}, sign...), enc...))
	return fmt.Sprintf("%X", h[:16])
}
