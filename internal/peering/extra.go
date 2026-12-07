package peering

import (
	"bytes"
	"crypto/ed25519"
	"errors"

	"trunadarmadr/internal/crypto"
)

// RequestPart strips the responder fields: what the initiator originally sent.
func (r *Record) RequestPart() *Record {
	c := r.clone()
	c.ResponderSign = nil
	c.ResponderEnc = nil
	return c
}

func (r *Record) requestInput() []byte {
	return append([]byte("initiator-request\x00"), r.Canonical()...)
}

func (r *Record) SignRequest(k *crypto.NodeKeys) ([]byte, error) {
	if !bytes.Equal(r.InitiatorSign, k.SignPub) || !bytes.Equal(r.InitiatorEnc, k.EncPub.Bytes()) {
		return nil, errors.New("request does not contain this node's keys")
	}
	return crypto.Sign(k.SignPriv, r.requestInput()), nil
}

func (r *Record) VerifyRequest(sig []byte) bool {
	if len(r.InitiatorSign) != ed25519.PublicKeySize {
		return false
	}
	return crypto.Verify(ed25519.PublicKey(r.InitiatorSign), r.requestInput(), sig)
}

func RevokeInput(hash []byte, at int64) []byte {
	var b bytes.Buffer
	b.WriteString("trunadarmadr-revoke-v1\x00")
	putBytes(&b, hash)
	putU64(&b, uint64(at))
	return b.Bytes()
}

func (r *Record) SignRevoke(k *crypto.NodeKeys, at int64) []byte {
	return crypto.Sign(k.SignPriv, RevokeInput(r.Hash(), at))
}

func (r *Record) VerifyRevoke(role Role, at int64, sig []byte) bool {
	sign, _, err := r.roleKeys(role)
	if err != nil || len(sign) != ed25519.PublicKeySize {
		return false
	}
	return crypto.Verify(ed25519.PublicKey(sign), RevokeInput(r.Hash(), at), sig)
}
