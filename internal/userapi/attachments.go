package userapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"trunadarmadr/internal/store"
)

// One byte over the limit, so an oversized file is rejected by the store with a clear error.
const uploadLimit = store.MaxAttachmentBytes + 1

type attachmentJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
}

type messageWithFiles struct {
	messageJSON
	Attachments []attachmentJSON `json:"attachments"`
}

func attachmentList(in []store.AttachmentInfo) []attachmentJSON {
	out := make([]attachmentJSON, 0, len(in))
	for _, a := range in {
		out = append(out, attachmentJSON{a.ID, a.Filename, a.ContentType, a.Size})
	}
	return out
}

func attachmentErr(err error) error {
	switch {
	case errors.Is(err, store.ErrTooManyAttachments):
		return httpCode(http.StatusConflict, "too_many_attachments", "too many attachments")
	case errors.Is(err, store.ErrAttachmentsTooLarge):
		return httpCode(http.StatusRequestEntityTooLarge, "attachments_too_large", "attachments too large")
	}
	return notFoundOr(err)
}

// uploadAttachment takes the raw file as the request body. The file name is in
// X-Filename (percent-encoded) and the type in Content-Type.
func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request, a *authed) error {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return httpCode(http.StatusRequestEntityTooLarge, "attachments_too_large", "attachments too large")
		}
		return httpCode(http.StatusBadRequest, "invalid_upload", "could not read the upload")
	}
	name := r.Header.Get("X-Filename")
	if u, err := url.PathUnescape(name); err == nil {
		name = u
	}
	info, err := s.Store.AddAttachment(r.Context(), a.User.ID, r.PathValue("id"), store.Attachment{
		Filename: name, ContentType: r.Header.Get("Content-Type"), Data: data,
	})
	if err != nil {
		return attachmentErr(err)
	}
	writeJSON(w, http.StatusCreated, attachmentList([]store.AttachmentInfo{*info})[0])
	return nil
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request, a *authed) error {
	if err := s.Store.DeleteAttachment(r.Context(), a.User.ID, r.PathValue("id"), r.PathValue("aid")); err != nil {
		return notFoundOr(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

// downloadAttachment always sends the file as an opaque download. The stored
// content type is never used, so a hostile file cannot run in this origin.
func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request, a *authed) error {
	att, err := s.Store.GetAttachment(r.Context(), a.User.ID, r.PathValue("id"), r.PathValue("aid"))
	if err != nil {
		return notFoundOr(err)
	}
	disp := mime.FormatMediaType("attachment", map[string]string{"filename": att.Filename})
	if disp == "" {
		disp = "attachment"
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", disp)
	h.Set("Content-Length", strconv.Itoa(len(att.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(att.Data)
	return nil
}
