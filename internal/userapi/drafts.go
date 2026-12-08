package userapi

import (
	"errors"
	"net/http"

	"trunadarmadr/internal/store"
)

type draftReq struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (d *draftReq) validate() error {
	if len(d.To) > store.MaxAddrLen {
		return httpCode(http.StatusBadRequest, "invalid_address", "address too long")
	}
	if len(d.Subject) > store.MaxSubjectLen {
		return httpCode(http.StatusBadRequest, "subject_too_long", "subject too long")
	}
	if len(d.Body) > store.MaxBodyLen {
		return httpCode(http.StatusRequestEntityTooLarge, "message_too_large", "message too large")
	}
	return nil
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request, a *authed, id string, status int) error {
	var req draftReq
	if err := decode(r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	id, err := s.Store.SaveDraft(r.Context(), &store.Draft{
		ID: id, UserID: a.User.ID, To: req.To, Subject: req.Subject, Body: req.Body,
	})
	switch {
	case errors.Is(err, store.ErrTooManyDrafts):
		return httpCode(http.StatusConflict, "too_many_drafts", "too many drafts; delete some first")
	case err != nil:
		return notFoundOr(err)
	}
	writeJSON(w, status, map[string]string{"id": id})
	return nil
}

func (s *Server) createDraft(w http.ResponseWriter, r *http.Request, a *authed) error {
	return s.saveDraft(w, r, a, "", http.StatusCreated)
}

func (s *Server) updateDraft(w http.ResponseWriter, r *http.Request, a *authed) error {
	return s.saveDraft(w, r, a, r.PathValue("id"), http.StatusOK)
}
