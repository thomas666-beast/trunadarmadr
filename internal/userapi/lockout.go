package userapi

import (
	"log"
	"net/http"
	"time"
)

func pairKey(name, ip string) string { return "u:" + name + "|" + ip }

// lockWait returns the seconds until login is allowed again, or 0 if it is allowed now.
func (s *Server) lockWait(name, ip string) int {
	var d time.Duration
	for _, w := range []time.Duration{
		s.pairFails.retryAfter(pairKey(name, ip)),
		s.userFails.retryAfter("u:" + name),
		s.ipFails.retryAfter("ip:" + ip),
	} {
		if w > d {
			d = w
		}
	}
	if d <= 0 {
		return 0
	}
	return int((d + time.Second - 1) / time.Second)
}

// recordFailure counts a failed login and audits the moment a limit is first reached.
func (s *Server) recordFailure(r *http.Request, name, ip string) {
	if s.pairFails.add(pairKey(name, ip)) == s.pairFails.max {
		s.auditLockout(r, ip, "user+ip: "+name)
	}
	if s.userFails.add("u:"+name) == s.userFails.max {
		s.auditLockout(r, ip, "user: "+name)
	}
	if s.ipFails.add("ip:"+ip) == s.ipFails.max {
		s.auditLockout(r, ip, "ip")
	}
}

func (s *Server) auditLockout(r *http.Request, ip, detail string) {
	if err := s.Store.Audit(r.Context(), "ip:"+ip, "login_locked", "", detail); err != nil {
		log.Printf("audit write failed: %v", err)
	}
}
