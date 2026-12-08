package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type OutboxItem struct {
	ID        string
	MessageID string
	PeerID    int64
	Attempts  int
}

func prepareMessage(m *Message) error {
	if !validFolders[m.Folder] {
		return fmt.Errorf("invalid folder %q", m.Folder)
	}
	if len(m.Subject) > MaxSubjectLen {
		return errors.New("subject too long")
	}
	if len(m.Body) > MaxBodyLen {
		return errors.New("body too large")
	}
	if err := NormalizeAttachments(m.Attachments); err != nil {
		return err
	}
	if m.ID == "" {
		m.ID = uuid.NewString()
	} else if !validID(m.ID) {
		return errors.New("invalid message id")
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	return nil
}

func insertMessageQ(ctx context.Context, q execer, m *Message) error {
	_, err := q.Exec(ctx, `
		INSERT INTO messages (id, user_id, folder, peer_id, from_addr, to_addr, subject, body, is_read, created_at)
		VALUES ($1::text::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		m.ID, m.UserID, m.Folder, m.PeerID, m.From, m.To, m.Subject, m.Body, m.IsRead, m.CreatedAt)
	if err != nil {
		return err
	}
	return insertAttachmentsQ(ctx, q, m.ID, m.Attachments)
}

// EnqueueOutbound stores the sender's copy and queues it for delivery, atomically.
func (s *Store) EnqueueOutbound(ctx context.Context, m *Message, peerID int64) (string, error) {
	if err := prepareMessage(m); err != nil {
		return "", err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if err := insertMessageQ(ctx, tx, m); err != nil {
		return "", err
	}
	outID := uuid.NewString()
	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox (id, message_id, peer_id) VALUES ($1::text::uuid, $2::text::uuid, $3)`,
		outID, m.ID, peerID); err != nil {
		return "", err
	}
	return outID, tx.Commit(ctx)
}

// InsertMessagePair stores two messages atomically (local delivery).
func (s *Store) InsertMessagePair(ctx context.Context, a, b *Message) error {
	if err := prepareMessage(a); err != nil {
		return err
	}
	if err := prepareMessage(b); err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := insertMessageQ(ctx, tx, a); err != nil {
		return err
	}
	if err := insertMessageQ(ctx, tx, b); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ClaimDueOutbox leases due items so two workers never send the same one.
func (s *Store) ClaimDueOutbox(ctx context.Context, limit int, lease time.Duration) ([]OutboxItem, error) {
	rows, err := s.Pool.Query(ctx, `
		UPDATE outbox SET next_try = now() + make_interval(secs => $2), attempts = attempts + 1
		WHERE id IN (
			SELECT id FROM outbox WHERE status='queued' AND next_try <= now()
			ORDER BY next_try LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING id::text, message_id::text, peer_id, attempts`,
		limit, lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxItem
	for rows.Next() {
		var it OutboxItem
		if err := rows.Scan(&it.ID, &it.MessageID, &it.PeerID, &it.Attempts); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) FinishOutbox(ctx context.Context, id, status, lastErr string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE outbox SET status=$2, last_error=NULLIF($3::text,'') WHERE id=$1::text::uuid`, id, status, lastErr)
	return err
}

func (s *Store) RetryOutbox(ctx context.Context, id string, delay time.Duration, lastErr string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE outbox SET next_try = now() + make_interval(secs => $2), last_error=$3
		WHERE id=$1::text::uuid AND status='queued'`, id, delay.Seconds(), lastErr)
	return err
}

// GetMessageForDelivery is for the delivery worker only; it is not scoped to a user.
func (s *Store) GetMessageForDelivery(ctx context.Context, id string) (*Message, error) {
	if !validID(id) {
		return nil, nil
	}
	var m Message
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, user_id, folder, peer_id, from_addr, to_addr, subject, body, is_read, created_at
		FROM messages WHERE id=$1::text::uuid`, id).
		Scan(&m.ID, &m.UserID, &m.Folder, &m.PeerID, &m.From, &m.To, &m.Subject, &m.Body, &m.IsRead, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// OutboxStatus lets a user see the delivery state of their own message.
func (s *Store) OutboxStatus(ctx context.Context, userID int64, messageID string) (status, lastErr string, attempts int, err error) {
	if !validID(messageID) {
		return "", "", 0, ErrNotFound
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT o.status, COALESCE(o.last_error,''), o.attempts
		FROM outbox o JOIN messages m ON m.id = o.message_id
		WHERE o.message_id=$1::text::uuid AND m.user_id=$2`, messageID, userID).
		Scan(&status, &lastErr, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func (s *Store) GetPeerByID(ctx context.Context, id int64) (*Peer, error) {
	return scanPeer(s.Pool.QueryRow(ctx, `SELECT `+peerCols+` FROM peers WHERE id=$1`, id))
}
