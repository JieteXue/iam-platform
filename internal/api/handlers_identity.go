package api

import (
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := pagination(r)
	items, total, err := s.store.ListUsers(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), r.URL.Query().Get("status"), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in model.CreateUserInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.Username == "" || in.DisplayName == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "username and display_name are required")
		return
	}
	if (strings.TrimSpace(in.Issuer) == "") != (strings.TrimSpace(in.Subject) == "") {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "issuer and subject must be provided together")
		return
	}
	u, err := s.store.CreateUser(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	u, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in model.UpdateUserInput
	if !decodeJSON(w, r, &in) {
		return
	}
	u, err := s.store.UpdateUser(r.Context(), id, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) disableUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	u, err := s.store.DisableUser(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) enableUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	u, err := s.store.EnableUser(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListIdentities(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

type createIdentityRequest struct {
	Issuer   string `json:"issuer"`
	Subject  string `json:"subject"`
	Provider string `json:"provider"`
}

func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in createIdentityRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Issuer) == "" || strings.TrimSpace(in.Subject) == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "issuer and subject are required")
		return
	}
	if in.Provider == "" {
		in.Provider = "keycloak"
	}
	out, err := s.store.CreateIdentity(r.Context(), id, in.Issuer, in.Subject, in.Provider, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listPlatforms(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPlatforms(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createPlatform(w http.ResponseWriter, r *http.Request) {
	var in model.CreatePlatformInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "code and name are required")
		return
	}
	if len(in.OwnerUserIDs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "at least one platform owner is required")
		return
	}
	if in.RequestedAttributes != nil {
		expanded := attributes.Expand(*in.RequestedAttributes)
		if err := attributes.Validate(expanded); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
			return
		}
		in.RequestedAttributes = &expanded
	}
	out, err := s.store.CreatePlatform(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if out.RequestedAttributes != nil && s.keycloak != nil {
		// The client may not exist yet; ensure it before writing mappers.
		if _, _, err := s.keycloak.EnsureWebClient(r.Context(), keycloak.WebClientSpec{ClientID: out.Code + "-web"}); err == nil {
			_ = s.syncAttributeMappers(r, out.Code+"-web", out.RequestedAttributes)
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

// updatePlatform renames a platform (global administrators only — the name is
// shown in every console, so a platform owner does not decide it).
func (s *Server) updatePlatform(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.RenamePlatform(r.Context(), id, in.Name, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getPlatform(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.GetPlatform(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
