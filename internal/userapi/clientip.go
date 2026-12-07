package userapi

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type proxyList []netip.Prefix

func parseProxies(list string) (proxyList, error) {
	var out proxyList
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(f)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q: want an IP or CIDR", f)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func (p proxyList) contains(a netip.Addr) bool {
	a = a.Unmap()
	for _, pre := range p {
		if pre.Contains(a) {
			return true
		}
	}
	return false
}

// SetTrustedProxies sets the proxies whose X-Forwarded-For header is believed.
// Call it before serving. An empty list ignores the header entirely.
func (s *Server) SetTrustedProxies(list string) error {
	p, err := parseProxies(list)
	if err != nil {
		return err
	}
	s.proxies = p
	return nil
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || len(s.proxies) == 0 || !s.proxies.contains(peer) {
		return host
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			return host
		}
		if !s.proxies.contains(a) {
			return a.Unmap().String()
		}
	}
	return host
}
