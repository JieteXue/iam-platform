package api

import (
	"net/http"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/store"
)

type notifyProviderTestInput struct {
	To string `json:"to"`
}

func (s *Server) listNotifyProviders(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ListNotifyProviders(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createNotifyProvider(w http.ResponseWriter, r *http.Request) {
	var in store.CreateNotifyProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.CreateNotifyProvider(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out.View())
}

func (s *Server) getNotifyProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	p, err := s.store.GetNotifyProvider(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p.View())
}

func (s *Server) updateNotifyProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in store.UpdateNotifyProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.UpdateNotifyProvider(r.Context(), id, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out.View())
}

func (s *Server) deleteNotifyProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteNotifyProvider(r.Context(), id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// testNotifyProvider sends a synchronous plain-text message. Delivery errors
// are reported as a successful HTTP response with ok=false, matching the
// webhook test endpoint so operators can see the failure in one place.
func (s *Server) testNotifyProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	p, err := s.store.GetNotifyProvider(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sendNotifyProviderTest(w, r, p)
}
