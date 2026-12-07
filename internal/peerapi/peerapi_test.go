package peerapi

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/crypto"
	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

var ctx = context.Background()

type testNode struct {
	*Node
	Srv *httptest.Server
}

func newTestNode(t *testing.T, url string) *testNode {
	t.Helper()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	keys, _, err := st.LoadOrCreateNodeKeys(ctx, "pass")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	n, err := New(srv.Listener.Addr().String(), keys, st)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = n.Handler()
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return &testNode{Node: n, Srv: srv}
}

func setup(t *testing.T) (*testNode, *testNode) {
	t.Helper()
	a := newTestNode(t, config.TestDatabaseURL())
	b := newTestNode(t, config.TestDatabaseURLB())
	pool := x509.NewCertPool()
	pool.AddCert(a.Srv.Certificate())
	pool.AddCert(b.Srv.Certificate())
	a.HTTP = NewHTTPClient(pool)
	b.HTTP = NewHTTPClient(pool)
	return a, b
}

func mustPeer(t *testing.T, n *testNode, host string) *store.Peer {
	t.Helper()
	p, err := n.Store.GetPeerByHost(ctx, host)
	if err != nil || p == nil {
		t.Fatalf("peer %s not found on %s (err=%v)", host, n.Host, err)
	}
	return p
}

func recordOf(t *testing.T, p *store.Peer) *peering.Record {
	t.Helper()
	var r peering.Record
	if err := json.Unmarshal(p.RecordJSON, &r); err != nil {
		t.Fatal(err)
	}
	return &r
}

func fpOf(n *testNode) string {
	return crypto.Fingerprint(n.Keys.SignPub, n.Keys.EncPub)
}

func activate(t *testing.T, a, b *testNode) {
	t.Helper()
	if err := a.RequestPeering(ctx, b.Host, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.AdminAccept(ctx, a.Host); err != nil {
		t.Fatal(err)
	}
}

func expectStatus(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), code) {
		t.Fatalf("expected an error containing %q, got %v", code, err)
	}
}

func TestHappyPath(t *testing.T) {
	a, b := setup(t)

	if err := a.RequestPeering(ctx, b.Host, ""); err != nil {
		t.Fatal(err)
	}
	pb := mustPeer(t, b, a.Host)
	if pb.State != string(peering.StateIncomingPending) {
		t.Fatalf("B state = %s", pb.State)
	}
	if pb.Fingerprint != fpOf(a) {
		t.Fatal("B shows the wrong fingerprint for A")
	}
	if peering.CanExchangeMessages(peering.State(pb.State)) {
		t.Fatal("pending peering must not exchange messages")
	}

	if err := b.AdminAccept(ctx, a.Host); err != nil {
		t.Fatal(err)
	}
	pa := mustPeer(t, a, b.Host)
	pb = mustPeer(t, b, a.Host)
	if pa.State != "active" || pb.State != "active" {
		t.Fatalf("states: A=%s B=%s", pa.State, pb.State)
	}
	if len(pa.RecordHash) == 0 || !bytes.Equal(pa.RecordHash, pb.RecordHash) {
		t.Fatal("both nodes must hold the same record hash")
	}
	rec := recordOf(t, pa)
	if !rec.VerifyAs(peering.RoleInitiator, pa.LocalSig) || !rec.VerifyAs(peering.RoleResponder, pa.PeerSig) {
		t.Fatal("A's stored signatures do not verify")
	}
	if !bytes.Equal(pa.PeerSig, pb.LocalSig) || !bytes.Equal(pa.LocalSig, pb.PeerSig) {
		t.Fatal("signatures differ between the two nodes")
	}
	if pa.Fingerprint != fpOf(b) {
		t.Fatal("A shows the wrong fingerprint for B")
	}
	var rows int
	a.Store.Pool.QueryRow(ctx, "SELECT count(*) FROM audit_log").Scan(&rows)
	if rows == 0 {
		t.Fatal("no audit entries written")
	}
}

func TestExpectedFingerprintBadFormat(t *testing.T) {
	a, b := setup(t)
	if err := a.RequestPeering(ctx, b.Host, "XYZ"); err == nil {
		t.Fatal("bad fingerprint format accepted")
	}
	if p, _ := a.Store.GetPeerByHost(ctx, b.Host); p != nil {
		t.Fatal("bad request left a row behind")
	}
}

func TestExpectedFingerprintMismatchBlocksActivation(t *testing.T) {
	a, b := setup(t)
	if err := a.RequestPeering(ctx, b.Host, strings.Repeat("A", 32)); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, b.AdminAccept(ctx, a.Host), "403")
	if mustPeer(t, a, b.Host).State != "outgoing_pending" {
		t.Fatal("A must stay outgoing_pending")
	}
	if mustPeer(t, b, a.Host).State != "awaiting_confirm" {
		t.Fatal("B must stay awaiting_confirm")
	}
}

func TestExpectedFingerprintMatch(t *testing.T) {
	a, b := setup(t)
	if err := a.RequestPeering(ctx, b.Host, strings.ToLower(fpOf(b))); err != nil {
		t.Fatal(err)
	}
	if err := b.AdminAccept(ctx, a.Host); err != nil {
		t.Fatal(err)
	}
	if mustPeer(t, a, b.Host).State != "active" {
		t.Fatal("A should be active")
	}
}

func TestForgedAcceptRejected(t *testing.T) {
	a, b := setup(t)
	evil, err := crypto.Generate()
	if err != nil {
		t.Fatal(err)
	}
	forge := func() AcceptRequest {
		rec := &peering.Record{
			Version:       peering.RecordVersion,
			InitiatorHost: a.Host,
			ResponderHost: b.Host,
			InitiatorSign: []byte(a.Keys.SignPub),
			InitiatorEnc:  a.Keys.EncPub.Bytes(),
			ResponderSign: []byte(evil.SignPub),
			ResponderEnc:  evil.EncPub.Bytes(),
			CreatedAt:     time.Now().Unix(),
			ExpiresAt:     time.Now().Add(time.Hour).Unix(),
			Nonce:         bytes.Repeat([]byte{7}, peering.NonceLen),
		}
		sig, err := rec.SignAs(peering.RoleResponder, evil)
		if err != nil {
			t.Fatal(err)
		}
		return AcceptRequest{Record: rec, Sig: sig}
	}

	expectStatus(t, b.post(ctx, a.Host, "/peer/v1/accept", forge(), nil), "404")

	if err := a.RequestPeering(ctx, b.Host, ""); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, b.post(ctx, a.Host, "/peer/v1/accept", forge(), nil), "403")
	if mustPeer(t, a, b.Host).State != "outgoing_pending" {
		t.Fatal("forged accept changed A's state")
	}
}

func TestHandshakeRejections(t *testing.T) {
	a, b := setup(t)

	rec, err := peering.NewRequest(a.Host, b.Host, a.Keys, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := rec.SignRequest(a.Keys)
	bad := append([]byte{}, sig...)
	bad[0] ^= 1
	expectStatus(t, a.post(ctx, b.Host, "/peer/v1/handshake", HandshakeRequest{Record: rec, Sig: bad}, nil), "403")

	wrong, err := peering.NewRequest(a.Host, "other.example.com", a.Keys, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	wsig, _ := wrong.SignRequest(a.Keys)
	expectStatus(t, a.post(ctx, b.Host, "/peer/v1/handshake", HandshakeRequest{Record: wrong, Sig: wsig}, nil), "400")

	peers, err := b.Store.ListPeers(ctx)
	if err != nil || len(peers) != 0 {
		t.Fatalf("rejected requests left rows: %d (err=%v)", len(peers), err)
	}
}

func TestDuplicateHandshakeConflict(t *testing.T) {
	a, b := setup(t)
	rec, _ := peering.NewRequest(a.Host, b.Host, a.Keys, time.Now(), time.Hour)
	sig, _ := rec.SignRequest(a.Keys)
	body := HandshakeRequest{Record: rec, Sig: sig}
	if err := a.post(ctx, b.Host, "/peer/v1/handshake", body, nil); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, a.post(ctx, b.Host, "/peer/v1/handshake", body, nil), "409")
}

func TestRevokePropagatesAndBlocksReplay(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	oldAccept := AcceptRequest{Record: recordOf(t, mustPeer(t, b, a.Host)), Sig: mustPeer(t, b, a.Host).LocalSig}

	if err := a.Revoke(ctx, b.Host); err != nil {
		t.Fatal(err)
	}
	pa, pb := mustPeer(t, a, b.Host), mustPeer(t, b, a.Host)
	if pa.State != "revoked" || pb.State != "revoked" {
		t.Fatalf("states: A=%s B=%s", pa.State, pb.State)
	}
	if peering.CanExchangeMessages(peering.State(pb.State)) {
		t.Fatal("revoked peering must not exchange messages")
	}
	if err := b.Revoke(ctx, a.Host); err == nil {
		t.Fatal("revoking twice should fail")
	}
	expectStatus(t, b.post(ctx, a.Host, "/peer/v1/accept", oldAccept, nil), "409")
}

func TestForgedRevokeRejected(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	evil, _ := crypto.Generate()
	rec := recordOf(t, mustPeer(t, a, b.Host))
	at := time.Now().Unix()

	forged := RevokeRequest{RecordHash: rec.Hash(), At: at, Sig: rec.SignRevoke(evil, at)}
	expectStatus(t, b.post(ctx, a.Host, "/peer/v1/revoke", forged, nil), "403")
	if mustPeer(t, a, b.Host).State != "active" {
		t.Fatal("forged revoke changed state")
	}

	unknown := RevokeRequest{RecordHash: bytes.Repeat([]byte{1}, 32), At: at, Sig: []byte("x")}
	expectStatus(t, b.post(ctx, a.Host, "/peer/v1/revoke", unknown, nil), "404")
}

func TestRejectThenRepeer(t *testing.T) {
	a, b := setup(t)
	if err := a.RequestPeering(ctx, b.Host, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.AdminReject(ctx, a.Host); err != nil {
		t.Fatal(err)
	}
	if mustPeer(t, b, a.Host).State != "rejected" {
		t.Fatal("B should be rejected")
	}
	if err := a.RequestPeering(ctx, b.Host, ""); err == nil {
		t.Fatal("A cannot send a second request while the first is pending")
	}
	if err := a.Revoke(ctx, b.Host); err != nil {
		t.Fatal(err)
	}
	activate(t, a, b)
	if mustPeer(t, a, b.Host).State != "active" || mustPeer(t, b, a.Host).State != "active" {
		t.Fatal("re-peering after rejection should work")
	}
}

func TestAcceptIsIdempotent(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	pa, pb := mustPeer(t, a, b.Host), mustPeer(t, b, a.Host)

	var resp AcceptResponse
	req := AcceptRequest{Record: recordOf(t, pb), Sig: pb.LocalSig}
	if err := b.post(ctx, a.Host, "/peer/v1/accept", req, &resp); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp.Sig, pa.LocalSig) {
		t.Fatal("retry returned a different signature")
	}
}
