package store

import (
	"context"
	"time"
)

const auditPurgeBatch = 10000

// PurgeAuditBefore deletes audit entries older than the cutoff in batches.
func (s *Store) PurgeAuditBefore(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	for {
		tag, err := s.Pool.Exec(ctx, `
DELETE FROM audit_log WHERE id IN (
  SELECT id FROM audit_log WHERE at < $1 ORDER BY at LIMIT $2)`, before, auditPurgeBatch)
		if err != nil {
			return total, err
		}
		n := tag.RowsAffected()
		total += n
		if n < auditPurgeBatch {
			return total, nil
		}
	}
}
