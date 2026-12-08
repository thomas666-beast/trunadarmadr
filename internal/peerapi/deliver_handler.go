package peerapi

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"time"

	"trunadarmadr/internal/envelope"
	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

const (
	MaxEnvelopeBytes = 12 << 20
	quotaWindow      = time.Hour
	defaultInbound   = 1000
)

func (n *Node) inboundLimit() int {
	if n.InboundPerHour > 0 {
		return n.InboundPerHour
	}
	return defaultInbound
}

// handleDeliver runs its checks from cheapest to most expensive.
// Failures are deliberately not written to the audit log, so junk traffic cannot fill it.
func (n *Node) handleDeliver(w http.ResponseWriter, r *http.Request) error {
	var env envelope.Envelope
	if err := decode(r, &env); err != nil {
		return err
	}
	if err := env.Check(); err != nil {
		return apiErr(400, "malformed envelope")
	}
	ctx := r.Context()

	p, err := n.Store.GetPeerByRecordHash(ctx, env.RecordHash)
	if err != nil {
		return err
	}
	if p == nil || p.State != string(peering.StateActive) {
		return apiErr(403, "no active peering")
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		return err
	}
	now := n.Now()
	if err := rec.Validate(now, true); err != nil {
		return apiErr(403, "peering is not current")
	}
	if !env.VerifySig(ed25519.PublicKey(p.PeerSignPub)) {
		return apiErr(403, "bad signature")
	}

	sent := time.Unix(env.SentAt, 0)
	if sent.After(now.Add(envelope.MaxFutureSkew)) || now.Sub(sent) > envelope.MaxAge {
		return apiErr(400, "message timestamp out of range")
	}

	seen, err := n.Store.SeenInbound(ctx, p.ID, env.MessageID)
	if err != nil {
		return err
	}
	if seen {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate"})
		return nil
	}

	count, err := n.Store.CountInboundSince(ctx, p.ID, now.Add(-quotaWindow))
	if err != nil {
		return err
	}
	limit := n.inboundLimit()
	if p.QuotaPerHour > 0 {
		limit = p.QuotaPerHour
	}
	if count >= limit {
		w.Header().Set("Retry-After", "60")
		return apiErr(429, "peer quota exceeded")
	}

	payload, err := env.Open(n.Keys)
	if err != nil {
		return apiErr(400, "cannot decrypt")
	}
	fromUser, fromHost, err := parseAddr(payload.From)
	if err != nil || fromHost != p.Hostname {
		return apiErr(400, "sender address does not match the peering")
	}
	toUser, toHost, err := parseAddr(payload.To)
	if err != nil || toHost != n.Host {
		return apiErr(400, "recipient is not on this node")
	}
	if len(payload.Subject) > store.MaxSubjectLen || len(payload.Body) > store.MaxBodyLen {
		return apiErr(400, "message too large")
	}
	atts := fromEnvelopeAttachments(payload.Attachments)
	if err := store.NormalizeAttachments(atts); err != nil {
		return apiErr(400, "attachments rejected")
	}
	rcpt, err := n.Store.GetUserByName(ctx, toUser)
	if err != nil {
		return err
	}
	if rcpt == nil || !rcpt.IsActive {
		return apiErr(404, "no such recipient")
	}

	m := &store.Message{
		UserID: rcpt.ID, Folder: "inbox", PeerID: &p.ID,
		From: fromUser + "@" + fromHost, To: toUser + "@" + toHost,
		Subject: payload.Subject, Body: payload.Body, CreatedAt: now.UTC(), Attachments: atts,
	}
	dup, err := n.Store.DeliverInbound(ctx, p.ID, env.MessageID, m)
	if err != nil {
		return err
	}
	status := "delivered"
	if dup {
		status = "duplicate"
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
	return nil
}
