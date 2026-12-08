package peerapi

import (
	"context"
	"crypto/ecdh"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"trunadarmadr/internal/envelope"
	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

const (
	MaxAttempts = 12
	outboxLease = 2 * time.Minute
	outboxBatch = 20
	maxBackoff  = time.Hour
	baseBackoff = 30 * time.Second
)

var (
	ErrNoPeering  = errors.New("no active peering with that company")
	ErrNoSuchUser = errors.New("no such local user")
)

func backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 10 {
		return maxBackoff
	}
	d := baseBackoff << (attempts - 1)
	if d > maxBackoff {
		return maxBackoff
	}
	return d
}

// Send queues a message from a local user. It never queues for an unpeered company.
func (n *Node) Send(ctx context.Context, from *store.User, to, subject, body string) (string, error) {
	return n.SendWithAttachments(ctx, from, to, subject, body, nil)
}

// SendWithAttachments is Send with files, which travel inside the encrypted payload.
func (n *Node) SendWithAttachments(ctx context.Context, from *store.User, to, subject, body string, atts []store.Attachment) (string, error) {
	if !from.IsActive {
		return "", errors.New("sender account is disabled")
	}
	toUser, toHost, err := parseAddr(to)
	if err != nil {
		return "", err
	}
	if len(subject) > store.MaxSubjectLen {
		return "", errors.New("subject too long")
	}
	if len(body) > store.MaxBodyLen {
		return "", envelope.ErrTooLarge
	}
	if err := store.NormalizeAttachments(atts); err != nil {
		return "", err
	}
	fromAddr := from.Username + "@" + n.Host
	toAddr := toUser + "@" + toHost

	if toHost == n.Host {
		return n.sendLocal(ctx, from, fromAddr, toUser, toAddr, subject, body, atts)
	}

	p, err := n.Store.GetPeerByHost(ctx, toHost)
	if err != nil {
		return "", err
	}
	if p == nil || p.State != string(peering.StateActive) {
		return "", fmt.Errorf("%w: %s", ErrNoPeering, toHost)
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		return "", err
	}
	if err := rec.Validate(n.Now(), true); err != nil {
		return "", fmt.Errorf("%w: %s (%v)", ErrNoPeering, toHost, err)
	}
	raw, err := json.Marshal(envelope.Payload{From: fromAddr, To: toAddr, Subject: subject, Body: body, Attachments: toEnvelopeAttachments(atts)})
	if err != nil {
		return "", err
	}
	if len(raw) > envelope.MaxPayloadBytes {
		return "", envelope.ErrTooLarge
	}

	m := &store.Message{
		UserID: from.ID, Folder: "sent", PeerID: &p.ID,
		From: fromAddr, To: toAddr, Subject: subject, Body: body, IsRead: true, Attachments: atts,
	}
	if _, err := n.Store.EnqueueOutbound(ctx, m, p.ID); err != nil {
		return "", err
	}
	return m.ID, nil
}

func (n *Node) sendLocal(ctx context.Context, from *store.User, fromAddr, toUser, toAddr, subject, body string, atts []store.Attachment) (string, error) {
	rcpt, err := n.Store.GetUserByName(ctx, toUser)
	if err != nil {
		return "", err
	}
	if rcpt == nil || !rcpt.IsActive {
		return "", fmt.Errorf("%w: %s", ErrNoSuchUser, toAddr)
	}
	sent := &store.Message{UserID: from.ID, Folder: "sent", From: fromAddr, To: toAddr, Subject: subject, Body: body, IsRead: true, Attachments: atts}
	in := &store.Message{UserID: rcpt.ID, Folder: "inbox", From: fromAddr, To: toAddr, Subject: subject, Body: body, Attachments: atts}
	if err := n.Store.InsertMessagePair(ctx, sent, in); err != nil {
		return "", err
	}
	return sent.ID, nil
}

// ProcessOutbox delivers due messages once and returns how many it handled.
func (n *Node) ProcessOutbox(ctx context.Context) (int, error) {
	items, err := n.Store.ClaimDueOutbox(ctx, outboxBatch, outboxLease)
	if err != nil {
		return 0, err
	}
	for _, it := range items {
		n.deliverOne(ctx, it)
	}
	return len(items), nil
}

// RunOutbox is the background worker loop.
func (n *Node) RunOutbox(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := n.ProcessOutbox(ctx); err != nil {
				log.Printf("outbox: %v", err)
			}
		}
	}
}

func (n *Node) deliverOne(ctx context.Context, it store.OutboxItem) {
	fail := func(reason string) {
		if err := n.Store.FinishOutbox(ctx, it.ID, "failed", reason); err != nil {
			log.Printf("outbox finish: %v", err)
		}
	}
	retry := func(reason string) {
		if it.Attempts >= MaxAttempts {
			fail("gave up: " + reason)
			return
		}
		if err := n.Store.RetryOutbox(ctx, it.ID, backoff(it.Attempts), reason); err != nil {
			log.Printf("outbox retry: %v", err)
		}
	}

	m, err := n.Store.GetMessageForDelivery(ctx, it.MessageID)
	if err != nil {
		retry(err.Error())
		return
	}
	if m == nil {
		fail("message no longer exists")
		return
	}
	p, err := n.Store.GetPeerByID(ctx, it.PeerID)
	if err != nil {
		retry(err.Error())
		return
	}
	if p == nil || p.State != string(peering.StateActive) {
		fail("peering is not active")
		return
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		fail("stored peering record is unreadable")
		return
	}
	if err := rec.Validate(n.Now(), true); err != nil {
		fail("peering is not current: " + err.Error())
		return
	}
	peerEnc, err := ecdh.X25519().NewPublicKey(p.PeerEncPub)
	if err != nil {
		fail("peer encryption key is invalid")
		return
	}
	files, err := n.Store.AttachmentsForDelivery(ctx, m.ID)
	if err != nil {
		retry(err.Error())
		return
	}
	env, err := envelope.Build(n.Keys, peerEnc, p.RecordHash, m.ID,
		&envelope.Payload{From: m.From, To: m.To, Subject: m.Subject, Body: m.Body, Attachments: toEnvelopeAttachments(files)}, n.Now())
	if err != nil {
		fail(err.Error())
		return
	}

	err = n.post(ctx, p.Hostname, "/peer/v1/deliver", env, nil)
	if err == nil {
		if err := n.Store.FinishOutbox(ctx, it.ID, "sent", ""); err != nil {
			log.Printf("outbox finish: %v", err)
		}
		return
	}
	var se *StatusError
	if errors.As(err, &se) && se.Code/100 == 4 && se.Code != 429 {
		fail(se.Msg)
		return
	}
	retry(err.Error())
}
