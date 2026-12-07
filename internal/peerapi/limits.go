package peerapi

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"trunadarmadr/internal/peering"
)

const maxPendingIncoming = 100

type rateEntry struct {
	hits     []time.Time
	notified time.Time
}

// rateLimiter is a per-key sliding window. Rejected requests are not counted.
type rateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	m      map[string]*rateEntry
	swept  time.Time
	now    func() time.Time
}

func newRateLimiter(max int, window time.Duration) *rateLimiter {
	return &rateLimiter{max: max, window: window, m: map[string]*rateEntry{}, now: time.Now}
}

// allow reports whether the request may proceed. notify is true at most once per
// window per key, on the first rejection, so callers can audit without flooding.
func (l *rateLimiter) allow(key string) (ok bool, retry time.Duration, notify bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	e := l.m[key]
	if e == nil {
		e = &rateEntry{}
		l.m[key] = e
	}
	cut := now.Add(-l.window)
	keep := e.hits[:0]
	for _, t := range e.hits {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	e.hits = keep
	if len(e.hits) < l.max {
		e.hits = append(e.hits, now)
		return true, 0, false
	}
	retry = e.hits[0].Add(l.window).Sub(now)
	if now.Sub(e.notified) > l.window {
		e.notified = now
		notify = true
	}
	return false, retry, notify
}

func (l *rateLimiter) sweep(now time.Time) {
	if now.Sub(l.swept) < l.window {
		return
	}
	l.swept = now
	cut := now.Add(-l.window)
	for k, e := range l.m {
		idle := len(e.hits) == 0 || !e.hits[len(e.hits)-1].After(cut)
		if idle && now.Sub(e.notified) > l.window {
			delete(l.m, k)
		}
	}
}

type rateKind int

const (
	rateControl rateKind = iota
	rateDeliver
)

type peerRates struct {
	once    sync.Once
	control *rateLimiter
	deliver *rateLimiter
}

func (p *peerRates) init() {
	p.once.Do(func() {
		p.control = newRateLimiter(20, time.Minute)
		p.deliver = newRateLimiter(600, time.Minute)
	})
}

// rateKey identifies a client; IPv6 addresses are grouped by /64.
func rateKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	a = a.Unmap()
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().String()
	}
	return a.String()
}

func (n *Node) limited(kind rateKind, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n.rates.init()
		l := n.rates.control
		if kind == rateDeliver {
			l = n.rates.deliver
		}
		key := rateKey(r)
		ok, retry, notify := l.allow(key)
		if ok {
			h(w, r)
			return
		}
		if notify && n.Store != nil {
			if err := n.Store.Audit(r.Context(), "ip:"+key, "peer_rate_limited", "", r.URL.Path); err != nil {
				log.Printf("audit write failed: %v", err)
			}
		}
		secs := int((retry + time.Second - 1) / time.Second)
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
	}
}

// checkPendingCap stops unauthenticated callers from filling the review queue.
func (n *Node) checkPendingCap(ctx context.Context) error {
	peers, err := n.Store.ListPeers(ctx)
	if err != nil {
		return err
	}
	count := 0
	for _, p := range peers {
		if p.State == string(peering.StateIncomingPending) {
			count++
		}
	}
	if count >= maxPendingIncoming {
		return apiErr(429, "too many pending peering requests")
	}
	return nil
}
