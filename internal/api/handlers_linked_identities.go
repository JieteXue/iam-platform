package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
)

// linkedIdentityView is one external account shown in the portal.
type linkedIdentityView struct {
	Provider   string `json:"provider"`
	Username   string `json:"username"`
	Subject    string `json:"subject"`
	ProfileURL string `json:"profile_url,omitempty"`
	AvatarURL  string `json:"avatar_url,omitempty"`
	CanStar    bool   `json:"can_star,omitempty"`
}

var linkableProviders = map[string]bool{"github": true}

func linkedIdentityViews(items []keycloak.FederatedIdentity) []linkedIdentityView {
	out := make([]linkedIdentityView, 0, len(items))
	for _, item := range items {
		view := linkedIdentityView{Provider: item.Provider, Username: item.Username, Subject: item.UserID}
		if item.Provider == "github" && item.Username != "" {
			view.ProfileURL = "https://github.com/" + item.Username
			view.AvatarURL = "https://github.com/" + item.Username + ".png?size=64"
		}
		out = append(out, view)
	}
	return out
}

// linkedIdentities performs the Keycloak lookups shared by the self and admin
// endpoints: the person's linked accounts plus whether GitHub can be linked.
func (s *Server) linkedIdentities(ctx context.Context, user model.User) ([]linkedIdentityView, map[string]map[string]bool, error) {
	kcID, err := s.keycloakUserID(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	items, err := s.keycloak.FederatedIdentities(ctx, kcID)
	if err != nil {
		return nil, nil, err
	}
	available, err := s.keycloak.IdentityProviderExists(ctx, "github")
	if err != nil {
		return nil, nil, err
	}
	views := linkedIdentityViews(items)
	if id, err := s.store.GetGitHubIdentity(ctx, user.ID); err == nil && !id.NeedsReconnect && hasScope(id.Scopes, "public_repo") {
		for i := range views {
			if views[i].Provider == "github" {
				views[i].CanStar = true
			}
		}
	}
	return views, map[string]map[string]bool{
		"github": {"available": available},
	}, nil
}

func (s *Server) listMyLinkedIdentities(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	items, providers, err := s.linkedIdentities(r.Context(), user)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "providers": providers})
}

func (s *Server) listUserLinkedIdentities(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items, providers, err := s.linkedIdentities(r.Context(), user)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "providers": providers})
}

// unlinkMyLinkedIdentity removes one external account from the caller. Only
// providers IAM knows how to render are accepted, so a typo cannot delete some
// other federation.
func (s *Server) unlinkMyLinkedIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	provider := strings.ToLower(strings.TrimSpace(chiURL(r, "provider")))
	if !linkableProviders[provider] {
		writeError(w, http.StatusNotFound, "not_linkable", "this provider cannot be unlinked here")
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	kcID, err := s.keycloakUserID(r.Context(), user)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	// Remember the login name for the audit trail before it disappears.
	username := ""
	if items, err := s.keycloak.FederatedIdentities(r.Context(), kcID); err == nil {
		for _, item := range items {
			if item.Provider == provider {
				username = item.Username
			}
		}
	}
	if err := s.keycloak.DeleteFederatedIdentity(r.Context(), kcID, provider); err != nil {
		if errors.Is(err, keycloak.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_linked", "that account is not linked")
			return
		}
		s.sessionError(w, err)
		return
	}
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "FEDERATED_IDENTITY_UNLINKED", "USER", user.ID,
		map[string]any{"provider": provider, "username": username, "keycloak_user_id": kcID})
	w.WriteHeader(http.StatusNoContent)
}
