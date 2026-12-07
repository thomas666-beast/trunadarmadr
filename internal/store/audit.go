package store

import "context"

func (s *Store) Audit(ctx context.Context, actor, action, peer, detail string) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO audit_log (actor, action, peer, detail) VALUES ($1, $2, NULLIF($3::text,''), $4)`,
		actor, action, peer, detail)
	return err
}
