package userapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/webui"
)

const (
	cookieName = "truna_session"
	maxBody    = 2 << 20
)

type Server struct {
	AuditRetention time.Duration // 0 keeps audit entries forever
	Store          *store.Store
	Node           *peerapi.Node
	CookieSecure   bool
	SessionTTL     time.Duration
	Now            func() time.Time

	secret    []byte
	userFails *limiter
	pairFails *limiter
	sendHits  *limiter
	ipFails   *limiter
	proxies   proxyList
}

func New(st *store.Store, node *peerapi.Node, secret string, cookieSecure bool) *Server {
	return &Server{
		Store:        st,
		Node:         node,
		CookieSecure: cookieSecure,
		SessionTTL:   12 * time.Hour,
		Now:          time.Now,
		secret:       []byte(secret),
		pairFails:    newLimiter(5, 15*time.Minute),
		sendHits:     newLimiter(200, time.Hour),
		userFails:    newLimiter(50, 15*time.Minute),
		ipFails:      newLimiter(30, 15*time.Minute),
	}
}

type httpError struct {
	Code int
	Msg  string
	Key  string // stable machine-readable code, optional
}

func (e *httpError) Error() string { return e.Msg }

func httpErr(code int, msg string) error { return &httpError{Code: code, Msg: msg} }

// httpCode is httpErr plus a stable code the UI translates.
func httpCode(status int, key, msg string) error {
	return &httpError{Code: status, Key: key, Msg: msg}
}

type authed struct {
	User    *store.User
	Session *store.Session
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, a *authed) error

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/login", s.handle(s.login, false))
	mux.HandleFunc("POST /api/v1/logout", s.handle(s.logout, true))
	mux.HandleFunc("GET /api/v1/me", s.handle(s.me, true))
	mux.HandleFunc("GET /api/v1/folders", s.handle(s.folders, true))
	mux.HandleFunc("GET /api/v1/messages", s.handle(s.listMessages, true))
	mux.HandleFunc("POST /api/v1/messages", s.handle(s.send, true))
	mux.HandleFunc("POST /api/v1/drafts", s.handle(s.createDraft, true))
	mux.HandleFunc("PUT /api/v1/drafts/{id}", s.handle(s.updateDraft, true))
	mux.HandleFunc("POST /api/v1/drafts/{id}/attachments", s.handleLimit(s.uploadAttachment, true, uploadLimit))
	mux.HandleFunc("DELETE /api/v1/drafts/{id}/attachments/{aid}", s.handle(s.deleteAttachment, true))
	mux.HandleFunc("GET /api/v1/messages/{id}/attachments/{aid}", s.handle(s.downloadAttachment, true))
	mux.HandleFunc("GET /api/v1/messages/{id}", s.handle(s.getMessage, true))
	mux.HandleFunc("DELETE /api/v1/messages/{id}", s.handle(s.deleteMessage, true))
	mux.HandleFunc("POST /api/v1/messages/{id}/read", s.handle(s.markRead, true))
	mux.HandleFunc("POST /api/v1/messages/{id}/move", s.handle(s.moveMessage, true))
	mux.HandleFunc("GET /api/v1/messages/{id}/delivery", s.handle(s.delivery, true))
	s.adminRoutes(mux)
	mux.Handle("/", webui.Handler())
	return mux
}

func (s *Server) handle(f handlerFunc, requireAuth bool) http.HandlerFunc {
	return s.handleLimit(f, requireAuth, maxBody)
}

func (s *Server) handleLimit(f handlerFunc, requireAuth bool, limit int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'")
		r.Body = http.MaxBytesReader(w, r.Body, limit)

		var a *authed
		if requireAuth {
			var err error
			if a, err = s.authenticate(r); err != nil {
				s.fail(w, err)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				got := []byte(r.Header.Get("X-CSRF-Token"))
				if subtle.ConstantTimeCompare(got, []byte(a.Session.CSRF)) != 1 {
					s.fail(w, httpCode(http.StatusForbidden, "csrf_invalid", "missing or invalid CSRF token"))
					return
				}
			}
		}
		if err := f(w, r, a); err != nil {
			s.fail(w, err)
		}
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		body := map[string]string{"error": he.Msg}
		if he.Key != "" {
			body["code"] = he.Key
		}
		writeJSON(w, he.Code, body)
		return
	}
	log.Printf("user api error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return httpCode(http.StatusRequestEntityTooLarge, "request_too_large", "request too large")
		}
		return httpCode(http.StatusBadRequest, "invalid_json", "invalid JSON body")
	}
	return nil
}

func (s *Server) tokenHash(token string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(token))
	return m.Sum(nil)
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Server) authenticate(r *http.Request) (*authed, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, httpCode(http.StatusUnauthorized, "not_signed_in", "not signed in")
	}
	sess, user, err := s.Store.GetSession(r.Context(), s.tokenHash(c.Value))
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, httpCode(http.StatusUnauthorized, "not_signed_in", "not signed in")
	}
	return &authed{User: user, Session: sess}, nil
}

// RunMaintenance runs periodic housekeeping (sessions, replay records, audit retention) until done is closed.
func (s *Server) RunMaintenance(done <-chan struct{}, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			s.maintain()
		}
	}
}
