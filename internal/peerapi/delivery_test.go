package peerapi

import (
	"bytes"
	"crypto/ecdh"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"trunadarmadr/internal/envelope"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

func mkUser(t *testing.T, n *testNode, name string) *store.User {
	t.Helper()
	u, err := users.Create(ctx, n.Store, name, "long-password-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func inbox(t *testing.T, n *testNode, u *store.User) []store.MessageSummary {
	t.Helper()
	list, err := n.Store.ListMessages(ctx, u.ID, "inbox", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// craft builds a valid envelope from node a to node b, as a's real worker would.
func craft(t *testing.T, a, b *testNode, from, to string, at time.Time) *envelope.Envelope {
	t.Helper()
	pa := mustPeer(t, a, b.Host)
	peerEnc, err := ecdh.X25519().NewPublicKey(pa.PeerEncPub)
	if err != nil {
		t.Fatal(err)
	}
	env, err := envelope.Build(a.Keys, peerEnc, pa.RecordHash, uuid.NewString(),
		&envelope.Payload{From: from, To: to, Subject: "s", Body: "b"}, at)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func deliver(a, b *testNode, env *envelope.Envelope) error {
	return a.post(ctx, b.Host, "/peer/v1/deliver", env, nil)
}

func TestSendAndDeliver(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	alice, bob := mkUser(t, a, "alice"), mkUser(t, b, "bob")

	id, err := a.Send(ctx, alice, "Bob@"+b.Host, "Hi", "Hello Bob")
	if err != nil {
		t.Fatal(err)
	}
	if sent, _ := a.Store.ListMessages(ctx, alice.ID, "sent", 10, 0); len(sent) != 1 {
		t.Fatal("sender has no copy in sent")
	}
	if status, _, _, _ := a.Store.OutboxStatus(ctx, alice.ID, id); status != "queued" {
		t.Fatalf("status before processing = %q", status)
	}

	if n, err := a.ProcessOutbox(ctx); err != nil || n != 1 {
		t.Fatalf("process: n=%d err=%v", n, err)
	}
	list := inbox(t, b, bob)
	if len(list) != 1 || list[0].Subject != "Hi" || list[0].From != "alice@"+a.Host || list[0].IsRead {
		t.Fatalf("inbox: %+v", list)
	}
	full, _ := b.Store.GetMessage(ctx, bob.ID, list[0].ID)
	if full == nil || full.Body != "Hello Bob" || full.PeerID == nil {
		t.Fatalf("message: %+v", full)
	}
	if status, _, _, _ := a.Store.OutboxStatus(ctx, alice.ID, id); status != "sent" {
		t.Fatalf("status after processing = %q", status)
	}
	if n, _ := a.ProcessOutbox(ctx); n != 0 {
		t.Fatal("nothing should be left to process")
	}
}

func TestSendWithoutPeeringFails(t *testing.T) {
	a, b := setup(t)
	alice := mkUser(t, a, "alice")

	_, err := a.Send(ctx, alice, "bob@"+b.Host, "x", "y")
	if !errors.Is(err, ErrNoPeering) {
		t.Fatalf("got %v, want ErrNoPeering", err)
	}
	if sent, _ := a.Store.ListMessages(ctx, alice.ID, "sent", 10, 0); len(sent) != 0 {
		t.Fatal("a refused message must not be stored")
	}
	if n, _ := a.ProcessOutbox(ctx); n != 0 {
		t.Fatal("a refused message must not be queued")
	}
}

func TestUnknownRecipientFailsPermanently(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	alice := mkUser(t, a, "alice")

	id, err := a.Send(ctx, alice, "ghost@"+b.Host, "x", "y")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := a.ProcessOutbox(ctx); n != 1 {
		t.Fatalf("processed %d", n)
	}
	status, lastErr, _, _ := a.Store.OutboxStatus(ctx, alice.ID, id)
	if status != "failed" || !strings.Contains(lastErr, "404") {
		t.Fatalf("status=%q err=%q", status, lastErr)
	}
	if n, _ := a.ProcessOutbox(ctx); n != 0 {
		t.Fatal("a permanent failure must not be retried")
	}
}

func TestDeliverRejections(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	bob := mkUser(t, b, "bob")
	fromAlice, toBob := "alice@"+a.Host, "bob@"+b.Host
	at := time.Now()

	unknownHash := craft(t, a, b, fromAlice, toBob, at)
	unknownHash.RecordHash = bytes.Repeat([]byte{9}, 32)

	badSig := craft(t, a, b, fromAlice, toBob, at)
	badSig.Sig[0] ^= 1

	tampered := craft(t, a, b, fromAlice, toBob, at)
	tampered.Sealed[40] ^= 1

	cases := []struct {
		name string
		code string
		env  *envelope.Envelope
	}{
		{"unknown record hash", "403", unknownHash},
		{"bad signature", "403", badSig},
		{"tampered ciphertext", "403", tampered},
		{"spoofed sender host", "400", craft(t, a, b, "alice@evil.example", toBob, at)},
		{"recipient on another node", "400", craft(t, a, b, fromAlice, "bob@other.example", at)},
		{"too old", "400", craft(t, a, b, fromAlice, toBob, at.Add(-100*time.Hour))},
		{"from the future", "400", craft(t, a, b, fromAlice, toBob, at.Add(time.Hour))},
		{"unknown user", "404", craft(t, a, b, fromAlice, "ghost@"+b.Host, at)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectStatus(t, deliver(a, b, c.env), c.code)
		})
	}
	if list := inbox(t, b, bob); len(list) != 0 {
		t.Fatalf("rejected messages reached the inbox: %d", len(list))
	}

	if err := deliver(a, b, craft(t, a, b, fromAlice, toBob, at)); err != nil {
		t.Fatalf("valid message rejected: %v", err)
	}
	if list := inbox(t, b, bob); len(list) != 1 {
		t.Fatalf("inbox has %d messages, want 1", len(list))
	}

	if err := a.Revoke(ctx, b.Host); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, deliver(a, b, craft(t, a, b, fromAlice, toBob, at)), "403")
	if list := inbox(t, b, bob); len(list) != 1 {
		t.Fatalf("message got through after revoke: %d", len(list))
	}
}

func TestDeliverReplayIsIdempotent(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	bob := mkUser(t, b, "bob")
	env := craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())

	for i, want := range []string{"delivered", "duplicate"} {
		var out map[string]string
		if err := a.post(ctx, b.Host, "/peer/v1/deliver", env, &out); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
		if out["status"] != want {
			t.Fatalf("attempt %d: status %q, want %q", i+1, out["status"], want)
		}
	}
	if list := inbox(t, b, bob); len(list) != 1 {
		t.Fatalf("replay created %d messages", len(list))
	}
}

func TestInboundQuota(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	bob := mkUser(t, b, "bob")
	b.InboundPerHour = 2

	for i := 0; i < 2; i++ {
		if err := deliver(a, b, craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())); err != nil {
			t.Fatalf("message %d: %v", i+1, err)
		}
	}
	expectStatus(t, deliver(a, b, craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())), "429")
	if list := inbox(t, b, bob); len(list) != 2 {
		t.Fatalf("inbox has %d messages, want 2", len(list))
	}
}

func TestLocalDelivery(t *testing.T) {
	a, _ := setup(t)
	alice, carol := mkUser(t, a, "alice"), mkUser(t, a, "carol")

	id, err := a.Send(ctx, alice, "carol@"+a.Host, "Lunch?", "12:30")
	if err != nil {
		t.Fatal(err)
	}
	if list := inbox(t, a, carol); len(list) != 1 || list[0].Subject != "Lunch?" {
		t.Fatalf("carol's inbox: %+v", list)
	}
	if sent, _ := a.Store.ListMessages(ctx, alice.ID, "sent", 10, 0); len(sent) != 1 {
		t.Fatal("alice has no sent copy")
	}
	if n, _ := a.ProcessOutbox(ctx); n != 0 {
		t.Fatal("local mail must not use the outbox")
	}
	if _, _, _, err := a.Store.OutboxStatus(ctx, alice.ID, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unexpected outbox row for local mail: %v", err)
	}
	if _, err := a.Send(ctx, alice, "nobody@"+a.Host, "x", "y"); !errors.Is(err, ErrNoSuchUser) {
		t.Fatalf("got %v, want ErrNoSuchUser", err)
	}
}

func TestRevokedBeforeDelivery(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	alice := mkUser(t, a, "alice")
	mkUser(t, b, "bob")

	id, err := a.Send(ctx, alice, "bob@"+b.Host, "x", "y")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Revoke(ctx, b.Host); err != nil {
		t.Fatal(err)
	}
	if n, _ := a.ProcessOutbox(ctx); n != 1 {
		t.Fatalf("processed %d", n)
	}
	status, lastErr, _, _ := a.Store.OutboxStatus(ctx, alice.ID, id)
	if status != "failed" || !strings.Contains(lastErr, "not active") {
		t.Fatalf("status=%q err=%q", status, lastErr)
	}
}

func TestRetryWhenPeerIsDown(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	alice := mkUser(t, a, "alice")
	mkUser(t, b, "bob")

	id, err := a.Send(ctx, alice, "bob@"+b.Host, "x", "y")
	if err != nil {
		t.Fatal(err)
	}
	b.Srv.Close()

	if n, _ := a.ProcessOutbox(ctx); n != 1 {
		t.Fatalf("processed %d", n)
	}
	status, lastErr, attempts, _ := a.Store.OutboxStatus(ctx, alice.ID, id)
	if status != "queued" || attempts != 1 || lastErr == "" {
		t.Fatalf("status=%q attempts=%d err=%q", status, attempts, lastErr)
	}
	if n, _ := a.ProcessOutbox(ctx); n != 0 {
		t.Fatal("retry should wait for the backoff delay")
	}
}

func TestPerPeerQuotaOverridesDefault(t *testing.T) {
	a, b := setup(t)
	activate(t, a, b)
	mkUser(t, b, "bob")
	if err := b.Store.SetPeerQuota(ctx, a.Host, 1); err != nil {
		t.Fatal(err)
	}
	if err := deliver(a, b, craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, deliver(a, b, craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())), "429")

	if err := b.Store.SetPeerQuota(ctx, a.Host, 0); err != nil {
		t.Fatal(err)
	}
	if err := deliver(a, b, craft(t, a, b, "alice@"+a.Host, "bob@"+b.Host, time.Now())); err != nil {
		t.Fatalf("removing the override should restore the default limit: %v", err)
	}
}
