package userapi

import (
	"log"
	"net/http"
	"strconv"
	"time"
)

// SetSendLimit sets the per-user hourly send cap. Zero or less disables it.
func (s *Server) SetSendLimit(perHour int) {
	if perHour <= 0 {
		s.sendHits = nil
		return
	}
	s.sendHits = newLimiter(perHour, time.Hour)
}

// checkSendLimit reserves one send for the user, or returns a 429 with Retry-After.
// The audit entry is written once, when the user reaches the cap.
func (s *Server) checkSendLimit(w http.ResponseWriter, r *http.Request, a *authed) error {
	if s.sendHits == nil {
		return nil
	}
	key := "send:" + a.User.Username
	if wait := s.sendHits.retryAfter(key); wait > 0 {
		secs := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		return httpCode(http.StatusTooManyRequests, "send_limited", "sending limit reached, try again later")
	}
	if s.sendHits.add(key) == s.sendHits.max {
		detail := strconv.Itoa(s.sendHits.max) + " per hour"
		if err := s.Store.Audit(r.Context(), "user:"+a.User.Username, "send_limited", "", detail); err != nil {
			log.Printf("audit write failed: %v", err)
		}
	}
	return nil
}
