package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	saltLen  = 16
	nonceLen = 12
)

var keystoreAAD = []byte("trunadarmadr-keystore-v1")

func deriveKey(passphrase string, salt []byte) []byte {
	return argon2.IDKey([]byte(passphrase), salt, 1, 64*1024, 4, 32)
}

func keystoreAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Protect output: salt(16) | nonce(12) | ciphertext.
func Protect(passphrase string, plaintext []byte) ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := keystoreAEAD(deriveKey(passphrase, salt))
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(append([]byte{}, salt...), nonce...)
	return aead.Seal(out, nonce, plaintext, keystoreAAD), nil
}

func Unprotect(passphrase string, blob []byte) ([]byte, error) {
	if len(blob) < saltLen+nonceLen+16 {
		return nil, errors.New("protected blob too short")
	}
	salt := blob[:saltLen]
	nonce := blob[saltLen : saltLen+nonceLen]
	aead, err := keystoreAEAD(deriveKey(passphrase, salt))
	if err != nil {
		return nil, err
	}
	pt, err := aead.Open(nil, nonce, blob[saltLen+nonceLen:], keystoreAAD)
	if err != nil {
		return nil, errors.New("cannot decrypt key: wrong passphrase or corrupted data")
	}
	return pt, nil
}

func (k *NodeKeys) PrivateBytes() (sign, enc []byte) {
	return []byte(k.SignPriv), k.EncPriv.Bytes()
}

func FromPrivateBytes(sign, enc []byte) (*NodeKeys, error) {
	if len(sign) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("bad signing key length %d", len(sign))
	}
	sp := ed25519.PrivateKey(append([]byte{}, sign...))
	ep, err := ecdh.X25519().NewPrivateKey(enc)
	if err != nil {
		return nil, err
	}
	return &NodeKeys{
		SignPub:  sp.Public().(ed25519.PublicKey),
		SignPriv: sp,
		EncPub:   ep.PublicKey(),
		EncPriv:  ep,
	}, nil
}
