package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	MaxSubjectLen = 998
	MaxBodyLen    = 1 << 20
)

var validFolders = map[string]bool{"inbox": true, "sent": true, "drafts": true, "trash": true}

type Message struct {
	ID          string
	UserID      int64
	Folder      string
	PeerID      *int64
	From        string
	To          string
	Subject     string
	Body        string
	IsRead      bool
	CreatedAt   time.Time
	Attachments []Attachment // only set when inserting; use ListAttachments to read
}

type MessageSummary struct {
	ID        string
	From      string
	To        string
	Subject   string
	Preview   string
	IsRead    bool
	CreatedAt time.Time
}

func validID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

func (s *Store) InsertMessage(ctx context.Context, m *Message) (string, error) {
	if !validFolders[m.Folder] {
		return "", fmt.Errorf("invalid folder %q", m.Folder)
	}
	if len(m.Subject) > MaxSubjectLen {
		return "", errors.New("subject too long")
	}
	if len(m.Body) > MaxBodyLen {
		return "", errors.New("body too large")
	}
	if m.ID == "" {
		m.ID = uuid.NewString()
	} else if !validID(m.ID) {
		return "", errors.New("invalid message id")
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO messages (id, user_id, folder, peer_id, from_addr, to_addr, subject, body, is_read, created_at)
		VALUES ($1::text::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		m.ID, m.UserID, m.Folder, m.PeerID, m.From, m.To, m.Subject, m.Body, m.IsRead, m.CreatedAt)
	if err != nil {
		return "", err
	}
	return m.ID, nil
}

func (s *Store) ListMessages(ctx context.Context, userID int64, folder string, limit, offset int) ([]MessageSummary, error) {
	if !validFolders[folder] {
		return nil, fmt.Errorf("invalid folder %q", folder)
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, from_addr, to_addr, subject, left(body, 140), is_read, created_at
		FROM messages WHERE user_id=$1 AND folder=$2
		ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`,
		userID, folder, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MessageSummary
	for rows.Next() {
		var m MessageSummary
		if err := rows.Scan(&m.ID, &m.From, &m.To, &m.Subject, &m.Preview, &m.IsRead, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMessage returns (nil, nil) if the message does not exist or belongs to someone else.
func (s *Store) GetMessage(ctx context.Context, userID int64, id string) (*Message, error) {
	if !validID(id) {
		return nil, nil
	}
	var m Message
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, user_id, folder, peer_id, from_addr, to_addr, subject, body, is_read, created_at
		FROM messages WHERE id=$1::text::uuid AND user_id=$2`, id, userID).
		Scan(&m.ID, &m.UserID, &m.Folder, &m.PeerID, &m.From, &m.To, &m.Subject, &m.Body, &m.IsRead, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) MarkRead(ctx context.Context, userID int64, id string, read bool) error {
	if !validID(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE messages SET is_read=$3 WHERE id=$1::text::uuid AND user_id=$2`, id, userID, read)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MoveMessage(ctx context.Context, userID int64, id, folder string) error {
	if !validFolders[folder] {
		return fmt.Errorf("invalid folder %q", folder)
	}
	if !validID(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE messages SET folder=$3 WHERE id=$1::text::uuid AND user_id=$2 AND folder<>'drafts' AND $3<>'drafts'`, id, userID, folder)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

// DeleteMessage moves a message to trash; deleting from trash, or a draft, removes it for good.
func (s *Store) DeleteMessage(ctx context.Context, userID int64, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE messages SET folder='trash' WHERE id=$1::text::uuid AND user_id=$2 AND folder NOT IN ('trash','drafts')`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	tag, err = s.Pool.Exec(ctx,
		`DELETE FROM messages WHERE id=$1::text::uuid AND user_id=$2 AND folder IN ('trash','drafts')`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UnreadCount(ctx context.Context, userID int64, folder string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx,
		`SELECT count(*) FROM messages WHERE user_id=$1 AND folder=$2 AND NOT is_read`, userID, folder).Scan(&n)
	return n, err
}
