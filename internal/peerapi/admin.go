package peerapi

import (
	"context"
	"encoding/json"
	"fmt"

	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

func (n *Node) loadPeer(ctx context.Context, host string) (*store.Peer, string, error) {
	h, err := peering.NormalizeHost(host)
	if err != nil {
		return nil, "", err
	}
	p, err := n.Store.GetPeerByHost(ctx, h)
	if err != nil {
		return nil, "", err
	}
	if p == nil {
		return nil, "", fmt.Errorf("no peer %q", h)
	}
	return p, h, nil
}

// RequestPeering is run by the initiating admin. expectedFP is optional but recommended.
func (n *Node) RequestPeering(ctx context.Context, host, expectedFP string) error {
	h, err := peering.NormalizeHost(host)
	if err != nil {
		return err
	}
	fp, err := normFingerprint(expectedFP)
	if err != nil {
		return err
	}
	existing, err := n.Store.GetPeerByHost(ctx, h)
	if err != nil {
		return err
	}
	state, expect := peering.StateNone, ""
	if existing != nil {
		state, expect = peering.State(existing.State), existing.State
	}
	if _, err := peering.Next(state, peering.EvSendRequest); err != nil {
		return err
	}
	rec, err := peering.NewRequest(n.Host, h, n.Keys, n.Now(), n.TTL)
	if err != nil {
		return err
	}
	sig, err := rec.SignRequest(n.Keys)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	p := &store.Peer{
		Hostname:            h,
		State:               string(peering.StateOutgoingPending),
		Role:                string(peering.RoleInitiator),
		ExpectedFingerprint: fp,
		RecordJSON:          raw,
		RecordHash:          rec.Hash(),
		LocalSig:            sig,
	}
	if err := n.Store.PutPeer(ctx, p, expect); err != nil {
		return err
	}
	n.audit(ctx, "admin", "peering_requested", h, "")
	if err := n.post(ctx, h, "/peer/v1/handshake", HandshakeRequest{Record: rec, Sig: sig}, nil); err != nil {
		n.audit(ctx, "system", "request_delivery_failed", h, err.Error())
		return fmt.Errorf("request saved but not delivered (Revoke to cancel, then retry): %w", err)
	}
	return nil
}

// AdminAccept approves an incoming request, signs the record and delivers it.
func (n *Node) AdminAccept(ctx context.Context, host string) error {
	p, h, err := n.loadPeer(ctx, host)
	if err != nil {
		return err
	}
	if _, err := peering.Next(peering.State(p.State), peering.EvAdminAccept); err != nil {
		return err
	}
	var req peering.Record
	if err := json.Unmarshal(p.RecordJSON, &req); err != nil {
		return err
	}
	if err := req.Validate(n.Now(), false); err != nil {
		return fmt.Errorf("request is no longer valid: %w", err)
	}
	rec, err := req.Accept(n.Keys)
	if err != nil {
		return err
	}
	sig, err := rec.SignAs(peering.RoleResponder, n.Keys)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	np := *p
	np.State = string(peering.StateAwaitingConfirm)
	np.RecordJSON = raw
	np.RecordHash = rec.Hash()
	np.LocalSig = sig
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return err
	}
	n.audit(ctx, "admin", "peering_accepted", h, "")
	return n.ResendAccept(ctx, h)
}

// ResendAccept delivers the signed record to the initiator and finishes the handshake.
func (n *Node) ResendAccept(ctx context.Context, host string) error {
	p, h, err := n.loadPeer(ctx, host)
	if err != nil {
		return err
	}
	if p.State != string(peering.StateAwaitingConfirm) {
		return fmt.Errorf("peer %q is in state %q, not awaiting confirmation", h, p.State)
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		return err
	}
	var resp AcceptResponse
	err = n.post(ctx, rec.InitiatorHost, "/peer/v1/accept", AcceptRequest{Record: &rec, Sig: p.LocalSig}, &resp)
	if err != nil {
		n.audit(ctx, "system", "accept_delivery_failed", h, err.Error())
		return fmt.Errorf("accepted locally but delivery failed (use ResendAccept): %w", err)
	}
	if !rec.VerifyAs(peering.RoleInitiator, resp.Sig) {
		n.audit(ctx, "system", "bad_confirm_signature", h, "")
		return fmt.Errorf("initiator returned an invalid signature")
	}
	if _, err := peering.Next(peering.StateAwaitingConfirm, peering.EvReceiveConfirm); err != nil {
		return err
	}
	np := *p
	np.State = string(peering.StateActive)
	np.PeerSig = resp.Sig
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return err
	}
	n.audit(ctx, "system", "peering_active", h, "fingerprint "+np.Fingerprint)
	return nil
}

func (n *Node) AdminReject(ctx context.Context, host string) error {
	p, h, err := n.loadPeer(ctx, host)
	if err != nil {
		return err
	}
	next, err := peering.Next(peering.State(p.State), peering.EvAdminReject)
	if err != nil {
		return err
	}
	np := *p
	np.State = string(next)
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return err
	}
	n.audit(ctx, "admin", "peering_rejected", h, "")
	return nil
}

// Revoke ends a peering (or cancels a pending one). Local state changes first.
func (n *Node) Revoke(ctx context.Context, host string) error {
	p, h, err := n.loadPeer(ctx, host)
	if err != nil {
		return err
	}
	next, err := peering.Next(peering.State(p.State), peering.EvRevoke)
	if err != nil {
		return err
	}
	np := *p
	np.State = string(next)
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return err
	}
	n.audit(ctx, "admin", "peering_revoked", h, "")
	if p.State != string(peering.StateActive) {
		return nil
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		return err
	}
	at := n.Now().Unix()
	body := RevokeRequest{RecordHash: rec.Hash(), At: at, Sig: rec.SignRevoke(n.Keys, at)}
	if err := n.post(ctx, h, "/peer/v1/revoke", body, nil); err != nil {
		n.audit(ctx, "system", "revoke_notify_failed", h, err.Error())
		return fmt.Errorf("%w: %v", ErrNotNotified, err)
	}
	return nil
}
