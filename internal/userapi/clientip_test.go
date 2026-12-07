package userapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func ipReq(remote string, xff ...string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	for _, v := range xff {
		r.Header.Add("X-Forwarded-For", v)
	}
	return r
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name, proxies string
		req           *http.Request
		want          string
	}{
		{"no proxies ignores header", "", ipReq("203.0.113.9:5555", "1.2.3.4"), "203.0.113.9"},
		{"trusted proxy uses header", "10.0.0.0/8", ipReq("10.0.0.2:1", "198.51.100.7"), "198.51.100.7"},
		{"untrusted peer cannot spoof", "10.0.0.0/8", ipReq("203.0.113.9:1", "1.2.3.4"), "203.0.113.9"},
		{"spoofed left entries ignored", "10.0.0.0/8", ipReq("10.0.0.2:1", "6.6.6.6, 198.51.100.7, 10.0.0.1"), "198.51.100.7"},
		{"multiple header lines", "10.0.0.0/8", ipReq("10.0.0.2:1", "6.6.6.6", "198.51.100.7"), "198.51.100.7"},
		{"malformed falls back to peer", "10.0.0.0/8", ipReq("10.0.0.2:1", "garbage"), "10.0.0.2"},
		{"missing header falls back to peer", "10.0.0.0/8", ipReq("10.0.0.2:1"), "10.0.0.2"},
		{"all hops trusted falls back to peer", "10.0.0.0/8", ipReq("10.0.0.2:1", "10.0.0.5"), "10.0.0.2"},
		{"ipv6", "::1", ipReq("[::1]:1", "2001:db8::5"), "2001:db8::5"},
		{"single ip entry", "127.0.0.1", ipReq("127.0.0.1:1", "198.51.100.7"), "198.51.100.7"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New(nil, nil, "x", false)
			if err := s.SetTrustedProxies(c.proxies); err != nil {
				t.Fatal(err)
			}
			if got := s.clientIP(c.req); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSetTrustedProxiesValidation(t *testing.T) {
	s := New(nil, nil, "x", false)
	if err := s.SetTrustedProxies("10.0.0.1, 192.168.0.0/16, ::1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTrustedProxies("nope"); err == nil {
		t.Fatal("expected an error for an invalid entry")
	}
}
