package peerapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	now := time.Now()
	l := newRateLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if ok, _, _ := l.allow("a"); !ok {
			t.Fatalf("request %d rejected", i+1)
		}
	}
	ok, retry, notify := l.allow("a")
	if ok || !notify || retry != time.Minute {
		t.Fatalf("got ok=%v notify=%v retry=%v", ok, notify, retry)
	}
	if _, _, again := l.allow("a"); again {
		t.Fatal("notify must fire once per window")
	}
	if ok, _, _ := l.allow("b"); !ok {
		t.Fatal("other keys must not be affected")
	}
	now = now.Add(61 * time.Second)
	if ok, _, _ := l.allow("a"); !ok {
		t.Fatal("limit should lift after the window")
	}
}

func TestRateKey(t *testing.T) {
	req := func(addr string) *http.Request {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = addr
		return r
	}
	if rateKey(req("[2001:db8::1]:1")) != rateKey(req("[2001:db8::2]:9")) {
		t.Fatal("same /64 should share a key")
	}
	if rateKey(req("[2001:db8:0:1::1]:1")) == rateKey(req("[2001:db8:0:2::1]:1")) {
		t.Fatal("different /64s must differ")
	}
	if rateKey(req("203.0.113.1:1")) == rateKey(req("203.0.113.2:1")) {
		t.Fatal("different IPv4 addresses must differ")
	}
}

func TestLimitedMiddleware(t *testing.T) {
	n := &Node{}
	n.rates.init()
	n.rates.control = newRateLimiter(2, time.Minute)
	h := n.limited(rateControl, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	do := func(addr string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/peer/v1/handshake", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	for i := 0; i < 2; i++ {
		if w := do("203.0.113.1:1"); w.Code != 200 {
			t.Fatalf("request %d: %d", i+1, w.Code)
		}
	}
	w := do("203.0.113.1:2")
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d / %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := do("203.0.113.9:1"); w.Code != 200 {
		t.Fatal("another IP must not be limited")
	}
}
