package store

import (
	"context"
	"errors"
)

const (
	MaxAddrLen = 512
	MaxDrafts  = 100
)

var ErrTooManyDrafts = errors.New("too many drafts")

type Draft struct {
	ID      string // empty = create a new draft
	UserID  int64
	From    string // used on create only
	To      string // may be empty or incomplete while typing
	Subject string
	Body    string
}

// SaveDraft creates a draft, or updates an existing draft owned by the user.
// It never touches messages outside the drafts folder.
func (s *Store) SaveDraft(ctx context.Context, d *Draft) (string, error) {
	if len(d.To) > MaxAddrLen || len(d.From) > MaxAddrLen {
		return "", errors.New("address too long")
	}
	if len(d.Subject) > MaxSubjectLen {
		return "", errors.New("subject too long")
	}
	if len(d.Body) > MaxBodyLen {
		return "", errors.New("body too large")
	}
	if d.ID == "" {
		var n int
		if err := s.Pool.QueryRow(ctx,
			`SELECT count(*) FROM messages WHERE user_id=$1 AND folder='drafts'`, d.UserID).Scan(&n); err != nil {
			return "", err
		}
		if n >= MaxDrafts {
			return "", ErrTooManyDrafts
		}
		return s.InsertMessage(ctx, &Message{
			UserID: d.UserID, Folder: "drafts", From: d.From, To: d.To,
			Subject: d.Subject, Body: d.Body, IsRead: true,
		})
	}
	if !validID(d.ID) {
		return "", ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx, `
UPDATE messages SET to_addr=$3, subject=$4, body=$5
WHERE id=$1::text::uuid AND user_id=$2 AND folder='drafts'`,
		d.ID, d.UserID, d.To, d.Subject, d.Body)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrNotFound
	}
	return d.ID, nil
}

// DeleteDraft removes a draft for good. It ignores messages in any other folder.
func (s *Store) DeleteDraft(ctx context.Context, userID int64, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx,
		`DELETE FROM messages WHERE id=$1::text::uuid AND user_id=$2 AND folder='drafts'`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
