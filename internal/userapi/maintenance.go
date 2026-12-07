package userapi

import (
	"log"
	"time"

	"trunadarmadr/internal/envelope"
)

// replayKeep is how long replay-protection rows are retained: the maximum
// accepted message age, the future skew, and a safety margin.
const replayKeep = envelope.MaxAge + envelope.MaxFutureSkew + time.Hour

// maintain runs one pass of periodic housekeeping.
func (s *Server) maintain() {
	ctx := contextBackground()
	if _, err := s.Store.PurgeExpiredSessions(ctx); err != nil {
		log.Printf("session purge: %v", err)
	}
	if n, err := s.Store.PurgeInboundBefore(ctx, time.Now().Add(-replayKeep)); err != nil {
		log.Printf("replay purge: %v", err)
	} else if n > 0 {
		log.Printf("replay purge: removed %d rows", n)
	}
	if s.AuditRetention > 0 {
		if n, err := s.Store.PurgeAuditBefore(ctx, time.Now().Add(-s.AuditRetention)); err != nil {
			log.Printf("audit purge: %v", err)
		} else if n > 0 {
			log.Printf("audit purge: removed %d rows", n)
		}
	}
}
