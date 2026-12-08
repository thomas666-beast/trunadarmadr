package envelope

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"trunadarmadr/internal/crypto"
)

const (
	Version         = 1
	MaxPayloadBytes = (1 << 20) + (16 << 10) + (7 << 20) + (16 << 10)
	MaxSealedBytes  = MaxPayloadBytes + 32 + 12 + 16
	MaxAge          = 72 * time.Hour
	MaxFutureSkew   = 5 * time.Minute
)

var ErrTooLarge = errors.New("message too large")

type Payload struct {
	From        string       `json:"from"`
	To          string       `json:"to"`
	Subject     string       `json:"subject"`
	Body        string       `json:"body"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

type Envelope struct {
	Version    int    `json:"version"`
	RecordHash []byte `json:"record_hash"`
	MessageID  string `json:"message_id"`
	SentAt     int64  `json:"sent_at"`
	Sealed     []byte `json:"sealed"`
	Sig        []byte `json:"sig"`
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

func (e *Envelope) header(label string) *bytes.Buffer {
	var b bytes.Buffer
	b.WriteString(label)
	putU32(&b, uint32(e.Version))
	putBytes(&b, e.RecordHash)
	putBytes(&b, []byte(e.MessageID))
	putU64(&b, uint64(e.SentAt))
	return &b
}

// aad binds the encrypted payload to this peering record, id and time.
func (e *Envelope) aad() []byte {
	return e.header("trunadarmadr-msg-aad-v1\x00").Bytes()
}

func (e *Envelope) signInput() []byte {
	b := e.header("trunadarmadr-msg-sig-v1\x00")
	putBytes(b, e.Sealed)
	return b.Bytes()
}

func (e *Envelope) Check() error {
	if e.Version != Version {
		return errors.New("unsupported envelope version")
	}
	if len(e.RecordHash) != 32 {
		return errors.New("bad record hash")
	}
	if u, err := uuid.Parse(e.MessageID); err != nil || u.String() != e.MessageID {
		return errors.New("bad message id")
	}
	if len(e.Sig) != ed25519.SignatureSize {
		return errors.New("bad signature length")
	}
	if len(e.Sealed) < 32+12+16 || len(e.Sealed) > MaxSealedBytes {
		return errors.New("bad sealed length")
	}
	return nil
}

func Build(sender *crypto.NodeKeys, peerEnc *ecdh.PublicKey, recordHash []byte, messageID string, p *Payload, now time.Time) (*Envelope, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxPayloadBytes {
		return nil, ErrTooLarge
	}
	e := &Envelope{
		Version:    Version,
		RecordHash: append([]byte(nil), recordHash...),
		MessageID:  messageID,
		SentAt:     now.Unix(),
	}
	sealed, err := crypto.Seal(peerEnc, raw, e.aad())
	if err != nil {
		return nil, err
	}
	e.Sealed = sealed
	e.Sig = crypto.Sign(sender.SignPriv, e.signInput())
	if err := e.Check(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *Envelope) VerifySig(pub ed25519.PublicKey) bool {
	if len(pub) != ed25519.PublicKeySize || len(e.Sig) != ed25519.SignatureSize {
		return false
	}
	return crypto.Verify(pub, e.signInput(), e.Sig)
}

func (e *Envelope) Open(receiver *crypto.NodeKeys) (*Payload, error) {
	raw, err := crypto.Open(receiver.EncPriv, e.Sealed, e.aad())
	if err != nil {
		return nil, errors.New("cannot decrypt")
	}
	var p Payload
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, errors.New("malformed payload")
	}
	return &p, nil
}
