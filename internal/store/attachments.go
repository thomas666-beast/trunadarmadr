package store

import (
	"context"
	"errors"
	"mime"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	MaxAttachments       = 5
	MaxAttachmentBytes   = 5 << 20 // total per message
	MaxAttachmentNameLen = 255
	maxContentTypeLen    = 100
	defaultContentType   = "application/octet-stream"
)

var (
	ErrTooManyAttachments  = errors.New("too many attachments")
	ErrAttachmentsTooLarge = errors.New("attachments too large")
)

type Attachment struct {
	ID          string
	Filename    string
	ContentType string
	Data        []byte
}

type AttachmentInfo struct {
	ID          string
	Filename    string
	ContentType string
	Size        int
}

// CleanFilename keeps only a safe base name: no directories, control or
// invisible formatting characters (which can disguise an extension), and at
// most MaxAttachmentNameLen bytes.
func CleanFilename(name string) string {
	s := strings.ToValidUTF8(name, "")
	s = strings.ReplaceAll(s, `\`, "/")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(path.Base(s))
	for len(s) > MaxAttachmentNameLen {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	if s == "" || s == "." || s == ".." {
		return "file"
	}
	return s
}

// CleanContentType keeps only type/subtype. The value is a hint for the UI;
// downloads are never served with it.
func CleanContentType(ct string) string {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil || !strings.Contains(mt, "/") || len(mt) > maxContentTypeLen {
		return defaultContentType
	}
	return mt
}

// NormalizeAttachments sanitises names and types in place and enforces the limits.
func NormalizeAttachments(atts []Attachment) error {
	if len(atts) > MaxAttachments {
		return ErrTooManyAttachments
	}
	total := 0
	for i := range atts {
		atts[i].Filename = CleanFilename(atts[i].Filename)
		atts[i].ContentType = CleanContentType(atts[i].ContentType)
		total += len(atts[i].Data)
	}
	if total > MaxAttachmentBytes {
		return ErrAttachmentsTooLarge
	}
	return nil
}

func insertAttachmentsQ(ctx context.Context, q execer, messageID string, atts []Attachment) error {
	for i := range atts {
		a := &atts[i]
		if _, err := q.Exec(ctx, `
INSERT INTO message_attachments (id, message_id, position, filename, content_type, size, data)
VALUES ($1::text::uuid, $2::text::uuid, $3, $4, $5, $6, $7)`,
			uuid.NewString(), messageID, i, a.Filename, a.ContentType, len(a.Data), a.Data); err != nil {
			return err
		}
	}
	return nil
}

// AddAttachment adds one file to a draft owned by the user. The draft row is
// locked, so two parallel uploads cannot exceed the limits.
func (s *Store) AddAttachment(ctx context.Context, userID int64, draftID string, a Attachment) (*AttachmentInfo, error) {
	if !validID(draftID) {
		return nil, ErrNotFound
	}
	a.Filename = CleanFilename(a.Filename)
	a.ContentType = CleanContentType(a.ContentType)
	if len(a.Data) > MaxAttachmentBytes {
		return nil, ErrAttachmentsTooLarge
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var one int
	err = tx.QueryRow(ctx, `
SELECT 1 FROM messages WHERE id=$1::text::uuid AND user_id=$2 AND folder='drafts' FOR UPDATE`,
		draftID, userID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var n, total, next int
	if err := tx.QueryRow(ctx, `
SELECT count(*), COALESCE(sum(size),0), COALESCE(max(position),-1)+1
FROM message_attachments WHERE message_id=$1::text::uuid`, draftID).Scan(&n, &total, &next); err != nil {
		return nil, err
	}
	if n >= MaxAttachments {
		return nil, ErrTooManyAttachments
	}
	if total+len(a.Data) > MaxAttachmentBytes {
		return nil, ErrAttachmentsTooLarge
	}
	id := uuid.NewString()
	if _, err := tx.Exec(ctx, `
INSERT INTO message_attachments (id, message_id, position, filename, content_type, size, data)
VALUES ($1::text::uuid, $2::text::uuid, $3, $4, $5, $6, $7)`,
		id, draftID, next, a.Filename, a.ContentType, len(a.Data), a.Data); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &AttachmentInfo{ID: id, Filename: a.Filename, ContentType: a.ContentType, Size: len(a.Data)}, nil
}

// ListAttachments returns metadata only, for a message owned by the user.
func (s *Store) ListAttachments(ctx context.Context, userID int64, messageID string) ([]AttachmentInfo, error) {
	if !validID(messageID) {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
SELECT a.id::text, a.filename, a.content_type, a.size
FROM message_attachments a JOIN messages m ON m.id = a.message_id
WHERE a.message_id=$1::text::uuid AND m.user_id=$2 ORDER BY a.position`, messageID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AttachmentInfo
	for rows.Next() {
		var a AttachmentInfo
		if err := rows.Scan(&a.ID, &a.Filename, &a.ContentType, &a.Size); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAttachment returns one file with its data, for a message owned by the user.
func (s *Store) GetAttachment(ctx context.Context, userID int64, messageID, attID string) (*Attachment, error) {
	if !validID(messageID) || !validID(attID) {
		return nil, ErrNotFound
	}
	var a Attachment
	err := s.Pool.QueryRow(ctx, `
SELECT a.id::text, a.filename, a.content_type, a.data
FROM message_attachments a JOIN messages m ON m.id = a.message_id
WHERE a.id=$1::text::uuid AND a.message_id=$2::text::uuid AND m.user_id=$3`,
		attID, messageID, userID).Scan(&a.ID, &a.Filename, &a.ContentType, &a.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// DeleteAttachment removes a file from a draft owned by the user.
func (s *Store) DeleteAttachment(ctx context.Context, userID int64, draftID, attID string) error {
	if !validID(draftID) || !validID(attID) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx, `
DELETE FROM message_attachments a USING messages m
WHERE a.id=$1::text::uuid AND a.message_id=$2::text::uuid
  AND m.id = a.message_id AND m.user_id=$3 AND m.folder='drafts'`, attID, draftID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) loadAttachments(ctx context.Context, query string, args ...any) ([]Attachment, error) {
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.Filename, &a.ContentType, &a.Data); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LoadAttachments returns files with data, for a message owned by the user
// (used to send a draft).
func (s *Store) LoadAttachments(ctx context.Context, userID int64, messageID string) ([]Attachment, error) {
	if !validID(messageID) {
		return nil, nil
	}
	return s.loadAttachments(ctx, `
SELECT a.id::text, a.filename, a.content_type, a.data
FROM message_attachments a JOIN messages m ON m.id = a.message_id
WHERE a.message_id=$1::text::uuid AND m.user_id=$2 ORDER BY a.position`, messageID, userID)
}

// AttachmentsForDelivery is for the delivery worker only; it is not scoped to a user.
func (s *Store) AttachmentsForDelivery(ctx context.Context, messageID string) ([]Attachment, error) {
	if !validID(messageID) {
		return nil, nil
	}
	return s.loadAttachments(ctx, `
SELECT id::text, filename, content_type, data
FROM message_attachments WHERE message_id=$1::text::uuid ORDER BY position`, messageID)
}
