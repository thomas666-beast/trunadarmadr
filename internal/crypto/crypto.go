package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/crypto/hkdf"
)

type NodeKeys struct {
	SignPub  ed25519.PublicKey
	SignPriv ed25519.PrivateKey
	EncPub   *ecdh.PublicKey
	EncPriv  *ecdh.PrivateKey
}

func Generate() (*NodeKeys, error) {
	sp, spr, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ep, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &NodeKeys{sp, spr, ep.PublicKey(), ep}, nil
}

// Fingerprint is shown to both admins to compare out of band.
func Fingerprint(sign ed25519.PublicKey, enc *ecdh.PublicKey) string {
	h := sha256.Sum256(append(append([]byte{}, sign...), enc.Bytes()...))
	return fmt.Sprintf("%X", h[:16])
}

// Seal output: ephPub(32) | nonce(12) | ciphertext.
func Seal(peerEnc *ecdh.PublicKey, plaintext, aad []byte) ([]byte, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	secret, err := eph.ECDH(peerEnc)
	if err != nil {
		return nil, err
	}
	aead, err := newAEAD(secret, eph.PublicKey().Bytes(), peerEnc.Bytes())
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(eph.PublicKey().Bytes(), nonce...)
	return aead.Seal(out, nonce, plaintext, aad), nil
}

func Open(priv *ecdh.PrivateKey, sealed, aad []byte) ([]byte, error) {
	if len(sealed) < 32+12+16 {
		return nil, fmt.Errorf("sealed message too short")
	}
	ephPub, err := ecdh.X25519().NewPublicKey(sealed[:32])
	if err != nil {
		return nil, err
	}
	secret, err := priv.ECDH(ephPub)
	if err != nil {
		return nil, err
	}
	aead, err := newAEAD(secret, sealed[:32], priv.PublicKey().Bytes())
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, sealed[32:44], sealed[44:], aad)
}

func newAEAD(secret, ephPub, recvPub []byte) (cipher.AEAD, error) {
	salt := append(append([]byte{}, ephPub...), recvPub...)
	r := hkdf.New(sha256.New, secret, salt, []byte("trunadarmadr-v1"))
	key := make([]byte, 32)
	if _, err := io.ReadFull(r, key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func Sign(priv ed25519.PrivateKey, data []byte) []byte { return ed25519.Sign(priv, data) }

func Verify(pub ed25519.PublicKey, data, sig []byte) bool {
	return ed25519.Verify(pub, data, sig)
}
