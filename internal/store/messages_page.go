package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrBadCursor is returned for a malformed paging cursor.
var ErrBadCursor = errors.New("invalid cursor")

var uuidText = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)

func encodeCursor(t time.Time, id string) string {
	raw := strconv.FormatInt(t.UnixMicro(), 10) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(c string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", ErrBadCursor
	}
	us, id, ok := strings.Cut(string(raw), "|")
	if !ok || !uuidText.MatchString(id) {
		return time.Time{}, "", ErrBadCursor
	}
	n, err := strconv.ParseInt(us, 10, 64)
	if err != nil {
		return time.Time{}, "", ErrBadCursor
	}
	return time.UnixMicro(n).UTC(), id, nil
}

// ListMessagesPage returns one page of a folder, newest first, starting after
// cursor (empty for the first page). next is empty when there are no more rows.
func (s *Store) ListMessagesPage(ctx context.Context, userID int64, folder string, limit int, cursor string) ([]MessageSummary, string, error) {
	if !validFolders[folder] {
		return nil, "", fmt.Errorf("invalid folder %q", folder)
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	args := []any{userID, folder}
	where := ""
	if cursor != "" {
		ts, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		args = append(args, ts, id)
		where = " AND (created_at, id) < ($3::timestamptz, $4::text::uuid)"
	}
	args = append(args, limit+1)
	sql := `
SELECT id::text, from_addr, to_addr, subject, left(body, 140), is_read, created_at
FROM messages WHERE user_id=$1 AND folder=$2` + where +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []MessageSummary
	for rows.Next() {
		var m MessageSummary
		if err := rows.Scan(&m.ID, &m.From, &m.To, &m.Subject, &m.Preview, &m.IsRead, &m.CreatedAt); err != nil {
			return nil, "", err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		last := out[len(out)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	return out, next, nil
}
