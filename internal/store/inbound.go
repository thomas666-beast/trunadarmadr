package store

import (
	"context"
	"time"
)

func (s *Store) SeenInbound(ctx context.Context, peerID int64, extID string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM inbound_seen WHERE peer_id=$1 AND message_id=$2)`, peerID, extID).Scan(&ok)
	return ok, err
}

func (s *Store) CountInboundSince(ctx context.Context, peerID int64, since time.Time) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx,
		`SELECT count(*) FROM inbound_seen WHERE peer_id=$1 AND received_at > $2`, peerID, since).Scan(&n)
	return n, err
}

// PurgeInboundBefore removes old replay-protection rows (keep them longer than the max message age).
func (s *Store) PurgeInboundBefore(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM inbound_seen WHERE received_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeliverInbound records the sender's message id and stores the message in one transaction.
func (s *Store) DeliverInbound(ctx context.Context, peerID int64, extID string, m *Message) (duplicate bool, err error) {
	if err := prepareMessage(m); err != nil {
		return false, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`INSERT INTO inbound_seen (peer_id, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, peerID, extID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return true, nil
	}
	if err := insertMessageQ(ctx, tx, m); err != nil {
		return false, err
	}
	return false, tx.Commit(ctx)
}
