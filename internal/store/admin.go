package store

import (
	"context"
	"time"
)

type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Peer   string    `json:"peer"`
	Detail string    `json:"detail"`
}

type AuditFilter struct {
	Action string
	Peer   string
	Limit  int
	Offset int
}

func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEntry, error) {
	if f.Limit < 1 || f.Limit > 500 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, at, actor, action, COALESCE(peer,''), COALESCE(detail,'')
		FROM audit_log
		WHERE ($1::text = '' OR action = $1::text) AND ($2::text = '' OR peer = $2::text)
		ORDER BY at DESC, id DESC LIMIT $3 OFFSET $4`,
		f.Action, f.Peer, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Action, &e.Peer, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetPeerQuota sets the hourly inbound limit for a peer; 0 restores the node default.
func (s *Store) SetPeerQuota(ctx context.Context, host string, perHour int) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE peers SET quota_per_hour = NULLIF($2::int, 0) WHERE hostname = $1`, host, perHour)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetUserPassword(ctx context.Context, id int64, passHash string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE users SET pass_hash=$2 WHERE id=$1`, id, passHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

type Stats struct {
	PeersByState    map[string]int `json:"peers_by_state"`
	OutboxByStatus  map[string]int `json:"outbox_by_status"`
	Users           int            `json:"users"`
	ActiveUsers     int            `json:"active_users"`
	Messages        int            `json:"messages"`
	InboundLastHour int            `json:"inbound_last_hour"`
}

func (s *Store) countBy(ctx context.Context, query string) (map[string]int, error) {
	rows, err := s.Pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func (s *Store) Stats(ctx context.Context) (*Stats, error) {
	st := &Stats{}
	var err error
	if st.PeersByState, err = s.countBy(ctx, `SELECT state, count(*)::int FROM peers GROUP BY state`); err != nil {
		return nil, err
	}
	if st.OutboxByStatus, err = s.countBy(ctx, `SELECT status, count(*)::int FROM outbox GROUP BY status`); err != nil {
		return nil, err
	}
	err = s.Pool.QueryRow(ctx,
		`SELECT count(*)::int, (count(*) FILTER (WHERE is_active))::int FROM users`).Scan(&st.Users, &st.ActiveUsers)
	if err != nil {
		return nil, err
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*)::int FROM messages`).Scan(&st.Messages); err != nil {
		return nil, err
	}
	err = s.Pool.QueryRow(ctx,
		`SELECT count(*)::int FROM inbound_seen WHERE received_at > now() - interval '1 hour'`).Scan(&st.InboundLastHour)
	if err != nil {
		return nil, err
	}
	return st, nil
}
