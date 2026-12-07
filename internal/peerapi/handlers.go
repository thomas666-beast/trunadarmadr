package peerapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

type apiError struct {
	Code int
	Msg  string
}

func (e *apiError) Error() string { return e.Msg }

func apiErr(code int, format string, a ...any) error {
	return &apiError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /peer/v1/handshake", n.limited(rateControl, n.wrap(n.handleHandshake)))
	mux.HandleFunc("POST /peer/v1/accept", n.limited(rateControl, n.wrap(n.handleAccept)))
	mux.HandleFunc("POST /peer/v1/revoke", n.limited(rateControl, n.wrap(n.handleRevoke)))
	mux.HandleFunc("POST /peer/v1/deliver", n.limited(rateDeliver, n.wrapLimit(MaxEnvelopeBytes, n.handleDeliver)))
	return mux
}

func (n *Node) wrap(f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return n.wrapLimit(16<<10, f)
}

func (n *Node) wrapLimit(limit int64, f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if err := f(w, r); err != nil {
			var ae *apiError
			if errors.As(err, &ae) {
				http.Error(w, ae.Msg, ae.Code)
				return
			}
			log.Printf("peer api error: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return apiErr(400, "invalid JSON body")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func asAPI(err error) error {
	if errors.Is(err, store.ErrStateConflict) {
		return apiErr(409, "state conflict")
	}
	return err
}

func (n *Node) handleHandshake(w http.ResponseWriter, r *http.Request) error {
	var req HandshakeRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	rec := req.Record
	if rec == nil {
		return apiErr(400, "missing record")
	}
	ctx := r.Context()
	if err := rec.ValidateRequest(n.Host, n.Now()); err != nil {
		return apiErr(400, "invalid request: %v", err)
	}
	if !rec.VerifyRequest(req.Sig) {
		return apiErr(403, "bad request signature")
	}
	existing, err := n.Store.GetPeerByHost(ctx, rec.InitiatorHost)
	if err != nil {
		return err
	}
	state, expect := peering.StateNone, ""
	if existing != nil {
		state, expect = peering.State(existing.State), existing.State
	}
	if _, err := peering.Next(state, peering.EvReceiveRequest); err != nil {
		return apiErr(409, "a request from this node cannot be accepted in its current state")
	}
	if existing == nil {
		if err := n.checkPendingCap(ctx); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	p := &store.Peer{
		Hostname:    rec.InitiatorHost,
		State:       string(peering.StateIncomingPending),
		Role:        string(peering.RoleResponder),
		PeerSignPub: rec.InitiatorSign,
		PeerEncPub:  rec.InitiatorEnc,
		Fingerprint: rec.Fingerprint(peering.RoleInitiator),
		RecordJSON:  raw,
		RecordHash:  rec.Hash(),
		PeerSig:     req.Sig,
	}
	if err := n.Store.PutPeer(ctx, p, expect); err != nil {
		return asAPI(err)
	}
	n.audit(ctx, "peer:"+rec.InitiatorHost, "handshake_received", rec.InitiatorHost, "fingerprint "+p.Fingerprint)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
	return nil
}

func (n *Node) handleAccept(w http.ResponseWriter, r *http.Request) error {
	var req AcceptRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	rec := req.Record
	if rec == nil {
		return apiErr(400, "missing record")
	}
	ctx := r.Context()
	if err := rec.Validate(n.Now(), true); err != nil {
		return apiErr(400, "invalid record: %v", err)
	}
	if rec.InitiatorHost != n.Host {
		return apiErr(403, "record is not addressed to this node")
	}
	if !rec.VerifyAs(peering.RoleResponder, req.Sig) {
		return apiErr(403, "bad responder signature")
	}
	p, err := n.Store.GetPeerByHost(ctx, rec.ResponderHost)
	if err != nil {
		return err
	}
	if p == nil {
		return apiErr(404, "no pending request for that node")
	}
	if p.State == string(peering.StateActive) && bytes.Equal(p.RecordHash, rec.Hash()) {
		writeJSON(w, http.StatusOK, AcceptResponse{Sig: p.LocalSig})
		return nil
	}
	if _, err := peering.Next(peering.State(p.State), peering.EvReceiveAccept); err != nil {
		return apiErr(409, "request is not awaiting acceptance")
	}
	var pending peering.Record
	if err := json.Unmarshal(p.RecordJSON, &pending); err != nil {
		return err
	}
	if !bytes.Equal(rec.RequestPart().Canonical(), pending.Canonical()) {
		n.audit(ctx, "peer:"+rec.ResponderHost, "accept_mismatch", rec.ResponderHost, "")
		return apiErr(403, "record does not match the original request")
	}
	fp := rec.Fingerprint(peering.RoleResponder)
	if p.ExpectedFingerprint != "" && p.ExpectedFingerprint != fp {
		n.audit(ctx, "peer:"+rec.ResponderHost, "accept_fingerprint_mismatch", rec.ResponderHost, "got "+fp)
		return apiErr(403, "fingerprint mismatch")
	}
	sig, err := rec.SignAs(peering.RoleInitiator, n.Keys)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	np := *p
	np.State = string(peering.StateActive)
	np.PeerSignPub = rec.ResponderSign
	np.PeerEncPub = rec.ResponderEnc
	np.Fingerprint = fp
	np.RecordJSON = raw
	np.RecordHash = rec.Hash()
	np.LocalSig = sig
	np.PeerSig = req.Sig
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return asAPI(err)
	}
	n.audit(ctx, "peer:"+rec.ResponderHost, "peering_active", rec.ResponderHost, "fingerprint "+fp)
	writeJSON(w, http.StatusOK, AcceptResponse{Sig: sig})
	return nil
}

func (n *Node) handleRevoke(w http.ResponseWriter, r *http.Request) error {
	var req RevokeRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p, err := n.Store.GetPeerByRecordHash(ctx, req.RecordHash)
	if err != nil {
		return err
	}
	if p == nil {
		return apiErr(404, "unknown peering")
	}
	var rec peering.Record
	if err := json.Unmarshal(p.RecordJSON, &rec); err != nil {
		return err
	}
	theirRole := peering.RoleInitiator
	if rec.InitiatorHost == n.Host {
		theirRole = peering.RoleResponder
	}
	if !rec.VerifyRevoke(theirRole, req.At, req.Sig) {
		n.audit(ctx, "peer:"+p.Hostname, "revoke_bad_signature", p.Hostname, "")
		return apiErr(403, "bad revoke signature")
	}
	if p.State == string(peering.StateRevoked) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
		return nil
	}
	next, err := peering.Next(peering.State(p.State), peering.EvRevoke)
	if err != nil {
		return apiErr(409, "peering cannot be revoked in its current state")
	}
	np := *p
	np.State = string(next)
	if err := n.Store.PutPeer(ctx, &np, p.State); err != nil {
		return asAPI(err)
	}
	n.audit(ctx, "peer:"+p.Hostname, "peering_revoked_by_peer", p.Hostname, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
	return nil
}
