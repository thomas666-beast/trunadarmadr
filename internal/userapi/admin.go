package userapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/peering"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

func (s *Server) admin(f handlerFunc) http.HandlerFunc {
	return s.handle(func(w http.ResponseWriter, r *http.Request, a *authed) error {
		if a.User.Role != "admin" {
			return httpErr(http.StatusForbidden, "admin only")
		}
		r = r.WithContext(peerapi.WithActor(r.Context(), "admin:"+a.User.Username))
		return f(w, r, a)
	}, true)
}

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/stats", s.admin(s.adminStats))
	mux.HandleFunc("GET /api/v1/admin/audit", s.admin(s.adminAudit))

	mux.HandleFunc("GET /api/v1/admin/peers", s.admin(s.adminListPeers))
	mux.HandleFunc("POST /api/v1/admin/peers", s.admin(s.adminRequestPeer))
	mux.HandleFunc("POST /api/v1/admin/peers/{host}/accept", s.admin(s.adminAccept))
	mux.HandleFunc("POST /api/v1/admin/peers/{host}/reject", s.admin(s.adminReject))
	mux.HandleFunc("POST /api/v1/admin/peers/{host}/resend", s.admin(s.adminResend))
	mux.HandleFunc("POST /api/v1/admin/peers/{host}/revoke", s.admin(s.adminRevoke))
	mux.HandleFunc("PUT /api/v1/admin/peers/{host}/quota", s.admin(s.adminQuota))

	mux.HandleFunc("GET /api/v1/admin/users", s.admin(s.adminListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", s.admin(s.adminCreateUser))
	mux.HandleFunc("POST /api/v1/admin/users/{name}/disable", s.admin(s.adminSetActive(false)))
	mux.HandleFunc("POST /api/v1/admin/users/{name}/enable", s.admin(s.adminSetActive(true)))
	mux.HandleFunc("POST /api/v1/admin/users/{name}/password", s.admin(s.adminResetPassword))
}

func (s *Server) audit(r *http.Request, a *authed, action, peer, detail string) {
	if err := s.Store.Audit(r.Context(), "admin:"+a.User.Username, action, peer, detail); err != nil {
		log.Printf("audit write failed: %v", err)
	}
}

func ok(w http.ResponseWriter, extra map[string]string) {
	if extra == nil {
		extra = map[string]string{}
	}
	if _, has := extra["status"]; !has {
		extra["status"] = "ok"
	}
	writeJSON(w, http.StatusOK, extra)
}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request, _ *authed) error {
	st, err := s.Store.Stats(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, st)
	return nil
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request, _ *authed) error {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, err := s.Store.ListAudit(r.Context(), store.AuditFilter{
		Action: q.Get("action"), Peer: q.Get("peer"), Limit: limit, Offset: offset,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": list})
	return nil
}

// ---- peers ----

type peerJSON struct {
	Host                string     `json:"host"`
	State               string     `json:"state"`
	Role                string     `json:"role"`
	Fingerprint         string     `json:"fingerprint"`
	ExpectedFingerprint string     `json:"expected_fingerprint"`
	QuotaPerHour        int        `json:"quota_per_hour"`
	ExpiresAt           *time.Time `json:"expires_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	Actions             []string   `json:"actions"`
}

func toPeerJSON(p *store.Peer) peerJSON {
	j := peerJSON{
		Host: p.Hostname, State: p.State, Role: p.Role, Fingerprint: p.Fingerprint,
		ExpectedFingerprint: p.ExpectedFingerprint, QuotaPerHour: p.QuotaPerHour,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	var rec peering.Record
	if len(p.RecordJSON) > 0 && json.Unmarshal(p.RecordJSON, &rec) == nil && rec.ExpiresAt > 0 {
		t := time.Unix(rec.ExpiresAt, 0).UTC()
		j.ExpiresAt = &t
	}
	j.Actions = peerActions(p)
	return j
}

func (s *Server) adminListPeers(w http.ResponseWriter, r *http.Request, _ *authed) error {
	list, err := s.Store.ListPeers(r.Context())
	if err != nil {
		return err
	}
	out := make([]peerJSON, 0, len(list))
	for _, p := range list {
		out = append(out, toPeerJSON(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"peers": out})
	return nil
}

func (s *Server) lookupPeer(r *http.Request) (*store.Peer, error) {
	host, err := peering.NormalizeHost(r.PathValue("host"))
	if err != nil {
		return nil, httpErr(http.StatusBadRequest, "invalid host")
	}
	p, err := s.Store.GetPeerByHost(r.Context(), host)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, httpErr(http.StatusNotFound, "no such peer")
	}
	return p, nil
}

func requireTransition(p *store.Peer, ev peering.Event) error {
	if _, err := peering.Next(peering.State(p.State), ev); err != nil {
		return httpErr(http.StatusConflict, err.Error())
	}
	return nil
}

func (s *Server) adminRequestPeer(w http.ResponseWriter, r *http.Request, a *authed) error {
	var req struct {
		Host                string `json:"host"`
		ExpectedFingerprint string `json:"expected_fingerprint"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	host, err := peering.NormalizeHost(req.Host)
	if err != nil {
		return httpErr(http.StatusBadRequest, err.Error())
	}
	if host == s.Node.Host {
		return httpErr(http.StatusBadRequest, "cannot peer a node with itself")
	}
	if err := peerapi.ValidateFingerprint(req.ExpectedFingerprint); err != nil {
		return httpErr(http.StatusBadRequest, err.Error())
	}
	existing, err := s.Store.GetPeerByHost(r.Context(), host)
	if err != nil {
		return err
	}
	if existing != nil {
		if err := requireTransition(existing, peering.EvSendRequest); err != nil {
			return err
		}
	}
	if err := s.Node.RequestPeering(r.Context(), host, req.ExpectedFingerprint); err != nil {
		return httpErr(http.StatusBadGateway, err.Error())
	}
	s.audit(r, a, "admin_request_peering", host, "")
	writeJSON(w, http.StatusCreated, map[string]string{"status": "requested"})
	return nil
}

func (s *Server) adminAccept(w http.ResponseWriter, r *http.Request, _ *authed) error {
	p, err := s.lookupPeer(r)
	if err != nil {
		return err
	}
	if err := requireTransition(p, peering.EvAdminAccept); err != nil {
		return err
	}
	if err := s.Node.AdminAccept(r.Context(), p.Hostname); err != nil {
		return httpErr(http.StatusBadGateway, err.Error())
	}
	ok(w, map[string]string{"status": "active"})
	return nil
}

func (s *Server) adminResend(w http.ResponseWriter, r *http.Request, _ *authed) error {
	p, err := s.lookupPeer(r)
	if err != nil {
		return err
	}
	if p.State != string(peering.StateAwaitingConfirm) {
		return httpErr(http.StatusConflict, "peer is not awaiting confirmation")
	}
	if err := s.Node.ResendAccept(r.Context(), p.Hostname); err != nil {
		return httpErr(http.StatusBadGateway, err.Error())
	}
	ok(w, map[string]string{"status": "active"})
	return nil
}

func (s *Server) adminReject(w http.ResponseWriter, r *http.Request, _ *authed) error {
	p, err := s.lookupPeer(r)
	if err != nil {
		return err
	}
	if err := requireTransition(p, peering.EvAdminReject); err != nil {
		return err
	}
	if err := s.Node.AdminReject(r.Context(), p.Hostname); err != nil {
		return err
	}
	ok(w, map[string]string{"status": "rejected"})
	return nil
}

func (s *Server) adminRevoke(w http.ResponseWriter, r *http.Request, _ *authed) error {
	p, err := s.lookupPeer(r)
	if err != nil {
		return err
	}
	if err := requireTransition(p, peering.EvRevoke); err != nil {
		return err
	}
	err = s.Node.Revoke(r.Context(), p.Hostname)
	if errors.Is(err, peerapi.ErrNotNotified) {
		ok(w, map[string]string{"status": "revoked", "warning": err.Error()})
		return nil
	}
	if err != nil {
		return err
	}
	ok(w, map[string]string{"status": "revoked"})
	return nil
}

func (s *Server) adminQuota(w http.ResponseWriter, r *http.Request, a *authed) error {
	p, err := s.lookupPeer(r)
	if err != nil {
		return err
	}
	var req struct {
		PerHour *int `json:"per_hour"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if req.PerHour == nil || *req.PerHour < 0 || *req.PerHour > 1000000 {
		return httpErr(http.StatusBadRequest, `"per_hour" must be 0 (default) to 1000000`)
	}
	if err := s.Store.SetPeerQuota(r.Context(), p.Hostname, *req.PerHour); err != nil {
		return err
	}
	s.audit(r, a, "peer_quota_set", p.Hostname, strconv.Itoa(*req.PerHour))
	ok(w, nil)
	return nil
}

// ---- users ----

type adminUserJSON struct {
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request, _ *authed) error {
	list, err := s.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	out := make([]adminUserJSON, 0, len(list))
	for _, u := range list {
		out = append(out, adminUserJSON{u.Username, u.Role, u.IsActive, u.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
	return nil
}

func (s *Server) adminCreateUser(w http.ResponseWriter, r *http.Request, a *authed) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	name, err := users.NormalizeUsername(req.Username)
	if err != nil {
		return httpErr(http.StatusBadRequest, err.Error())
	}
	if len(req.Password) < users.MinPasswordLen || len(req.Password) > users.MaxPasswordLen {
		return httpErr(http.StatusBadRequest, "password must be "+strconv.Itoa(users.MinPasswordLen)+"-"+strconv.Itoa(users.MaxPasswordLen)+" characters")
	}
	if req.Role != "user" && req.Role != "admin" {
		return httpErr(http.StatusBadRequest, `role must be "user" or "admin"`)
	}
	u, err := users.Create(r.Context(), s.Store, name, req.Password, req.Role)
	if errors.Is(err, store.ErrUserExists) {
		return httpErr(http.StatusConflict, "user already exists")
	}
	if err != nil {
		return err
	}
	s.audit(r, a, "user_created", "", u.Username+" ("+u.Role+")")
	writeJSON(w, http.StatusCreated, map[string]string{"username": u.Username, "role": u.Role})
	return nil
}

func (s *Server) lookupUser(r *http.Request) (*store.User, error) {
	name, err := users.NormalizeUsername(r.PathValue("name"))
	if err != nil {
		return nil, httpErr(http.StatusBadRequest, "invalid username")
	}
	u, err := s.Store.GetUserByName(r.Context(), name)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, httpErr(http.StatusNotFound, "no such user")
	}
	return u, nil
}

func (s *Server) adminSetActive(active bool) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a *authed) error {
		u, err := s.lookupUser(r)
		if err != nil {
			return err
		}
		if !active && u.ID == a.User.ID {
			return httpErr(http.StatusConflict, "you cannot disable your own account")
		}
		if err := s.Store.SetUserActive(r.Context(), u.ID, active); err != nil {
			return err
		}
		action := "user_enabled"
		if !active {
			action = "user_disabled"
			if err := s.Store.DeleteUserSessions(r.Context(), u.ID); err != nil {
				return err
			}
		}
		s.audit(r, a, action, "", u.Username)
		ok(w, nil)
		return nil
	}
}

func (s *Server) adminResetPassword(w http.ResponseWriter, r *http.Request, a *authed) error {
	u, err := s.lookupUser(r)
	if err != nil {
		return err
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if len(req.Password) < users.MinPasswordLen || len(req.Password) > users.MaxPasswordLen {
		return httpErr(http.StatusBadRequest, "password length is out of range")
	}
	if err := users.SetPassword(r.Context(), s.Store, u.Username, req.Password); err != nil {
		return err
	}
	s.audit(r, a, "user_password_reset", "", u.Username)
	ok(w, nil)
	return nil
}

// peerActions lists what an admin may do with this peer right now, straight from the state machine.
func peerActions(p *store.Peer) []string {
	out := []string{}
	for _, c := range []struct {
		name string
		ev   peering.Event
	}{
		{"accept", peering.EvAdminAccept},
		{"reject", peering.EvAdminReject},
		{"revoke", peering.EvRevoke},
		{"request", peering.EvSendRequest},
	} {
		if _, err := peering.Next(peering.State(p.State), c.ev); err == nil {
			out = append(out, c.name)
		}
	}
	if p.State == string(peering.StateAwaitingConfirm) {
		out = append(out, "resend")
	}
	return out
}
