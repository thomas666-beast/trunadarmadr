package peering

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"trunadarmadr/internal/crypto"
)

const (
	RecordVersion   = 1
	NonceLen        = 16
	maxClockSkew    = 5 * time.Minute
	canonicalPrefix = "trunadarmadr-peering-v1\x00"
)

type Role string

const (
	RoleInitiator Role = "initiator"
	RoleResponder Role = "responder"
)

type Record struct {
	Version       int    `json:"version"`
	InitiatorHost string `json:"initiator_host"`
	ResponderHost string `json:"responder_host"`
	InitiatorSign []byte `json:"initiator_sign_pub"`
	InitiatorEnc  []byte `json:"initiator_enc_pub"`
	ResponderSign []byte `json:"responder_sign_pub,omitempty"`
	ResponderEnc  []byte `json:"responder_enc_pub,omitempty"`
	CreatedAt     int64  `json:"created_at"`
	ExpiresAt     int64  `json:"expires_at"`
	Nonce         []byte `json:"nonce"`
}

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// NormalizeHost lowercases and validates host or host:port. No scheme, no path.
func NormalizeHost(h string) (string, error) {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" || !hostRe.MatchString(h) {
		return "", fmt.Errorf("invalid hostname %q", h)
	}
	return h, nil
}

func NewRequest(initHost, respHost string, k *crypto.NodeKeys, now time.Time, ttl time.Duration) (*Record, error) {
	ih, err := NormalizeHost(initHost)
	if err != nil {
		return nil, err
	}
	rh, err := NormalizeHost(respHost)
	if err != nil {
		return nil, err
	}
	if ih == rh {
		return nil, errors.New("cannot peer a node with itself")
	}
	if ttl <= 0 {
		return nil, errors.New("ttl must be positive")
	}
	nonce := make([]byte, NonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	r := &Record{
		Version:       RecordVersion,
		InitiatorHost: ih,
		ResponderHost: rh,
		InitiatorSign: append([]byte{}, k.SignPub...),
		InitiatorEnc:  append([]byte{}, k.EncPub.Bytes()...),
		CreatedAt:     now.Unix(),
		ExpiresAt:     now.Add(ttl).Unix(),
		Nonce:         nonce,
	}
	if err := r.Validate(now, false); err != nil {
		return nil, err
	}
	return r, nil
}

// Accept returns a copy of the request with the responder's keys filled in.
func (r *Record) Accept(responder *crypto.NodeKeys) (*Record, error) {
	if len(r.ResponderSign) != 0 || len(r.ResponderEnc) != 0 {
		return nil, errors.New("record already has responder keys")
	}
	c := r.clone()
	c.ResponderSign = append([]byte{}, responder.SignPub...)
	c.ResponderEnc = append([]byte{}, responder.EncPub.Bytes()...)
	return c, nil
}

func (r *Record) clone() *Record {
	c := *r
	c.InitiatorSign = append([]byte(nil), r.InitiatorSign...)
	c.InitiatorEnc = append([]byte(nil), r.InitiatorEnc...)
	c.ResponderSign = append([]byte(nil), r.ResponderSign...)
	c.ResponderEnc = append([]byte(nil), r.ResponderEnc...)
	c.Nonce = append([]byte(nil), r.Nonce...)
	return &c
}

func putU32(b *bytes.Buffer, v uint32) {
	var t [4]byte
	binary.BigEndian.PutUint32(t[:], v)
	b.Write(t[:])
}

func putU64(b *bytes.Buffer, v uint64) {
	var t [8]byte
	binary.BigEndian.PutUint64(t[:], v)
	b.Write(t[:])
}

func putBytes(b *bytes.Buffer, p []byte) {
	putU32(b, uint32(len(p)))
	b.Write(p)
}

// Canonical is a fixed-order, length-prefixed encoding. No JSON ambiguity.
func (r *Record) Canonical() []byte {
	var b bytes.Buffer
	b.WriteString(canonicalPrefix)
	putU32(&b, uint32(r.Version))
	putBytes(&b, []byte(r.InitiatorHost))
	putBytes(&b, []byte(r.ResponderHost))
	putBytes(&b, r.InitiatorSign)
	putBytes(&b, r.InitiatorEnc)
	putBytes(&b, r.ResponderSign)
	putBytes(&b, r.ResponderEnc)
	putU64(&b, uint64(r.CreatedAt))
	putU64(&b, uint64(r.ExpiresAt))
	putBytes(&b, r.Nonce)
	return b.Bytes()
}

// Hash identifies this exact peering. Later it binds each message to it.
func (r *Record) Hash() []byte {
	h := sha256.Sum256(r.Canonical())
	return h[:]
}

func (r *Record) complete() bool {
	return len(r.ResponderSign) > 0 && len(r.ResponderEnc) > 0
}

func (r *Record) roleKeys(role Role) (sign, enc []byte, err error) {
	switch role {
	case RoleInitiator:
		return r.InitiatorSign, r.InitiatorEnc, nil
	case RoleResponder:
		return r.ResponderSign, r.ResponderEnc, nil
	}
	return nil, nil, fmt.Errorf("unknown role %q", role)
}

func (r *Record) sigInput(role Role) []byte {
	return append([]byte(string(role)+"\x00"), r.Canonical()...)
}

func (r *Record) SignAs(role Role, k *crypto.NodeKeys) ([]byte, error) {
	if !r.complete() {
		return nil, errors.New("record is not complete")
	}
	sign, enc, err := r.roleKeys(role)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sign, k.SignPub) || !bytes.Equal(enc, k.EncPub.Bytes()) {
		return nil, errors.New("record does not contain this node's keys for that role")
	}
	return crypto.Sign(k.SignPriv, r.sigInput(role)), nil
}

func (r *Record) VerifyAs(role Role, sig []byte) bool {
	if !r.complete() {
		return false
	}
	sign, _, err := r.roleKeys(role)
	if err != nil || len(sign) != ed25519.PublicKeySize {
		return false
	}
	return crypto.Verify(ed25519.PublicKey(sign), r.sigInput(role), sig)
}

func (r *Record) Fingerprint(role Role) string {
	sign, enc, err := r.roleKeys(role)
	if err != nil {
		return ""
	}
	return crypto.FingerprintRaw(sign, enc)
}

func checkKeys(name string, sign, enc []byte) error {
	if len(sign) != ed25519.PublicKeySize {
		return fmt.Errorf("%s signing key has bad length %d", name, len(sign))
	}
	if _, err := ecdh.X25519().NewPublicKey(enc); err != nil {
		return fmt.Errorf("%s encryption key invalid: %w", name, err)
	}
	return nil
}

func (r *Record) Validate(now time.Time, requireComplete bool) error {
	if r.Version != RecordVersion {
		return fmt.Errorf("unsupported record version %d", r.Version)
	}
	for _, h := range []string{r.InitiatorHost, r.ResponderHost} {
		n, err := NormalizeHost(h)
		if err != nil || n != h {
			return fmt.Errorf("hostname %q is not normalized", h)
		}
	}
	if r.InitiatorHost == r.ResponderHost {
		return errors.New("initiator and responder are the same node")
	}
	if err := checkKeys("initiator", r.InitiatorSign, r.InitiatorEnc); err != nil {
		return err
	}
	if requireComplete {
		if err := checkKeys("responder", r.ResponderSign, r.ResponderEnc); err != nil {
			return err
		}
	} else if len(r.ResponderSign) != 0 || len(r.ResponderEnc) != 0 {
		return errors.New("request must not contain responder keys")
	}
	if len(r.Nonce) != NonceLen {
		return errors.New("bad nonce length")
	}
	if r.ExpiresAt <= r.CreatedAt {
		return errors.New("record expires before it is created")
	}
	if now.Unix() >= r.ExpiresAt {
		return errors.New("record expired")
	}
	if r.CreatedAt > now.Add(maxClockSkew).Unix() {
		return errors.New("record created in the future")
	}
	return nil
}

// ValidateRequest is run by the receiving node on an incoming request.
func (r *Record) ValidateRequest(ownHost string, now time.Time) error {
	own, err := NormalizeHost(ownHost)
	if err != nil {
		return err
	}
	if err := r.Validate(now, false); err != nil {
		return err
	}
	if r.ResponderHost != own {
		return fmt.Errorf("request is addressed to %q, not %q", r.ResponderHost, own)
	}
	return nil
}
