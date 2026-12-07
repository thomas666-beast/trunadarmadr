package peerapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"trunadarmadr/internal/crypto"
	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
)

var ErrNotNotified = errors.New("peer was not notified")

type HandshakeRequest struct {
	Record *peering.Record `json:"record"`
	Sig    []byte          `json:"sig"`
}

type AcceptRequest struct {
	Record *peering.Record `json:"record"`
	Sig    []byte          `json:"sig"`
}

type AcceptResponse struct {
	Sig []byte `json:"sig"`
}

type RevokeRequest struct {
	RecordHash []byte `json:"record_hash"`
	At         int64  `json:"at"`
	Sig        []byte `json:"sig"`
}

type Node struct {
	rates peerRates
	Host  string
	Keys  *crypto.NodeKeys
	Store *store.Store
	HTTP  *http.Client
	TTL   time.Duration
	Now   func() time.Time

	// InboundPerHour caps accepted messages per peer per hour (0 = default 1000).
	InboundPerHour int
}

// NewHTTPClient verifies peer certificates (TLS 1.3 only) and never follows redirects.
func NewHTTPClient(roots *x509.CertPool) *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func New(host string, keys *crypto.NodeKeys, st *store.Store) (*Node, error) {
	h, err := peering.NormalizeHost(host)
	if err != nil {
		return nil, err
	}
	return &Node{
		Host:  h,
		Keys:  keys,
		Store: st,
		HTTP:  NewHTTPClient(nil),
		TTL:   365 * 24 * time.Hour,
		Now:   time.Now,
	}, nil
}

func (n *Node) audit(ctx context.Context, actor, action, peer, detail string) {
	if actor == "admin" {
		if name, ok := ctx.Value(actorKey{}).(string); ok {
			actor = name
		}
	}
	if err := n.Store.Audit(ctx, actor, action, peer, detail); err != nil {
		log.Printf("audit write failed: %v", err)
	}
}

func (n *Node) post(ctx context.Context, host, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return &StatusError{Host: host, Code: resp.StatusCode, Msg: fmt.Sprintf("peer %s returned %d: %s", host, resp.StatusCode, strings.TrimSpace(string(data)))}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func normFingerprint(s string) (string, error) {
	s = strings.NewReplacer(" ", "", ":", "", "-", "").Replace(strings.TrimSpace(s))
	s = strings.ToUpper(s)
	if s == "" {
		return "", nil
	}
	if len(s) != 32 {
		return "", errors.New("fingerprint must be 32 hex characters")
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return "", errors.New("fingerprint must be hexadecimal")
		}
	}
	return s, nil
}
