package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

func (s *Server) listPlatformOwners(w http.ResponseWriter, r *http.Request) {
	id, ok := platformPathUUID(w, r)
	if !ok {
		return
	}
	items, err := s.store.ListPlatformOwners(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

type addPlatformOwnerRequest struct {
	UserID uuid.UUID `json:"user_id"`
}

func (s *Server) addPlatformOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := platformPathUUID(w, r)
	if !ok {
		return
	}
	var in addPlatformOwnerRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.UserID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_id is required")
		return
	}
	out, err := s.store.AddPlatformOwner(r.Context(), id, in.UserID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) removePlatformOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := platformPathUUID(w, r)
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId")
	if !ok {
		return
	}
	if err := s.store.RemovePlatformOwner(r.Context(), id, userID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
