package userapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trunadarmadr/internal/envelope"
	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

func contextBackground() context.Context { return context.Background() }

type userJSON struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	Address  string `json:"address"`
	CSRF     string `json:"csrf"`
}

func (s *Server) meBody(u *store.User, csrf string) userJSON {
	return userJSON{Username: u.Username, Role: u.Role, Address: u.Username + "@" + s.Node.Host, CSRF: csrf}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, _ *authed) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	name := strings.ToLower(strings.TrimSpace(req.Username))
	if len(name) > 64 {
		name = name[:64]
	}
	ip := s.clientIP(r)
	if wait := s.lockWait(name, ip); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		return httpCode(http.StatusTooManyRequests, "login_locked", "too many failed attempts, try again later")
	}

	u, err := users.Authenticate(r.Context(), s.Store, req.Username, req.Password)
	if errors.Is(err, users.ErrInvalidCredentials) {
		s.recordFailure(r, name, ip)
		return httpCode(http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
	}
	if err != nil {
		return err
	}
	s.pairFails.reset(pairKey(name, ip))

	token, err := randomToken()
	if err != nil {
		return err
	}
	csrf, err := randomToken()
	if err != nil {
		return err
	}
	expires := s.Now().Add(s.SessionTTL)
	if err := s.Store.CreateSession(r.Context(), s.tokenHash(token), u.ID, csrf, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: s.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, s.meBody(u, csrf))
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, a *authed) error {
	if err := s.Store.DeleteSession(r.Context(), a.Session.TokenHash); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed out"})
	return nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, a *authed) error {
	writeJSON(w, http.StatusOK, s.meBody(a.User, a.Session.CSRF))
	return nil
}

func (s *Server) folders(w http.ResponseWriter, r *http.Request, a *authed) error {
	type folder struct {
		Name   string `json:"name"`
		Unread int    `json:"unread"`
	}
	out := []folder{}
	for _, name := range []string{"inbox", "sent", "drafts", "trash"} {
		n, err := s.Store.UnreadCount(r.Context(), a.User.ID, name)
		if err != nil {
			return err
		}
		out = append(out, folder{Name: name, Unread: n})
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": out})
	return nil
}

type summaryJSON struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	Preview   string    `json:"preview"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

type messageJSON struct {
	ID        string    `json:"id"`
	Folder    string    `json:"folder"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request, a *authed) error {
	q := r.URL.Query()
	folder := q.Get("folder")
	if folder == "" {
		folder = "inbox"
	}
	if !store.ValidFolder(folder) {
		return httpCode(http.StatusBadRequest, "invalid_folder", "invalid folder")
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, next, err := s.Store.ListMessagesPage(r.Context(), a.User.ID, folder, limit, q.Get("cursor"))
	if errors.Is(err, store.ErrBadCursor) {
		return httpCode(http.StatusBadRequest, "invalid_cursor", "invalid cursor")
	}
	if err != nil {
		return err
	}
	out := make([]summaryJSON, 0, len(list))
	for _, m := range list {
		out = append(out, summaryJSON{m.ID, m.From, m.To, m.Subject, m.Preview, m.IsRead, m.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": out, "next": next})
	return nil
}

func (s *Server) getMessage(w http.ResponseWriter, r *http.Request, a *authed) error {
	m, err := s.Store.GetMessage(r.Context(), a.User.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	if m == nil {
		return httpCode(http.StatusNotFound, "not_found", "not found")
	}
	atts, err := s.Store.ListAttachments(r.Context(), a.User.ID, m.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, messageWithFiles{
		messageJSON: messageJSON{m.ID, m.Folder, m.From, m.To, m.Subject, m.Body, m.IsRead, m.CreatedAt},
		Attachments: attachmentList(atts),
	})
	return nil
}

func notFoundOr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpCode(http.StatusNotFound, "not_found", "not found")
	}
	return err
}

func (s *Server) markRead(w http.ResponseWriter, r *http.Request, a *authed) error {
	var req struct {
		Read *bool `json:"read"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if req.Read == nil {
		return httpCode(http.StatusBadRequest, "read_required", `"read" is required`)
	}
	if err := s.Store.MarkRead(r.Context(), a.User.ID, r.PathValue("id"), *req.Read); err != nil {
		return notFoundOr(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func (s *Server) moveMessage(w http.ResponseWriter, r *http.Request, a *authed) error {
	var req struct {
		Folder string `json:"folder"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if !store.ValidFolder(req.Folder) {
		return httpCode(http.StatusBadRequest, "invalid_folder", "invalid folder")
	}
	if err := s.Store.MoveMessage(r.Context(), a.User.ID, r.PathValue("id"), req.Folder); err != nil {
		return notFoundOr(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request, a *authed) error {
	if err := s.Store.DeleteMessage(r.Context(), a.User.ID, r.PathValue("id")); err != nil {
		return notFoundOr(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func (s *Server) delivery(w http.ResponseWriter, r *http.Request, a *authed) error {
	status, lastErr, attempts, err := s.Store.OutboxStatus(r.Context(), a.User.ID, r.PathValue("id"))
	if err != nil {
		return notFoundOr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "attempts": attempts, "error": lastErr})
	return nil
}

func (s *Server) send(w http.ResponseWriter, r *http.Request, a *authed) error {
	var req struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
		DraftID string `json:"draft_id"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if err := peerapi.ValidateAddress(req.To); err != nil {
		return httpCode(http.StatusBadRequest, "invalid_address", err.Error())
	}
	if len(req.Subject) > store.MaxSubjectLen {
		return httpCode(http.StatusBadRequest, "subject_too_long", "subject too long")
	}
	if len(req.Body) > store.MaxBodyLen {
		return httpCode(http.StatusRequestEntityTooLarge, "message_too_large", "message too large")
	}
	if err := s.checkSendLimit(w, r, a); err != nil {
		return err
	}
	if req.DraftID != "" {
		d, err := s.Store.GetMessage(r.Context(), a.User.ID, req.DraftID)
		if err != nil {
			return err
		}
		if d == nil || d.Folder != "drafts" {
			return httpCode(http.StatusNotFound, "not_found", "draft not found")
		}
	}
	var atts []store.Attachment
	if req.DraftID != "" {
		var lerr error
		if atts, lerr = s.Store.LoadAttachments(r.Context(), a.User.ID, req.DraftID); lerr != nil {
			return lerr
		}
	}
	id, err := s.Node.SendWithAttachments(r.Context(), a.User, req.To, req.Subject, req.Body, atts)
	switch {
	case errors.Is(err, peerapi.ErrNoPeering):
		return httpCode(http.StatusUnprocessableEntity, "no_peering", err.Error())
	case errors.Is(err, peerapi.ErrNoSuchUser):
		return httpCode(http.StatusNotFound, "no_such_user", err.Error())
	case errors.Is(err, envelope.ErrTooLarge):
		return httpCode(http.StatusRequestEntityTooLarge, "message_too_large", "message too large")
	case err != nil:
		return err
	}
	if req.DraftID != "" {
		// best effort: the message is already queued; a leftover draft is harmless
		_ = s.Store.DeleteDraft(r.Context(), a.User.ID, req.DraftID)
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
	return nil
}
