package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	gh "github.com/JieteXue/iam-platform/internal/github"
)

var _ = authn.Identity{}

// --- admin repo allow-list -------------------------------------------------

// --- admin repo allow-list -------------------------------------------------

func (s *Server) adminListGitHubRepos(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListGitHubRepos(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"allow_any": s.githubStarAllowAny,
		"daily_cap": s.githubStarDailyCap,
	})
}

func (s *Server) adminAddGitHubRepo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Owner string `json:"owner"`
		Name  string `json:"name"`
		Repo  string `json:"repo"`
		Kind  string `json:"kind"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	owner, name := strings.TrimSpace(in.Owner), strings.TrimSpace(in.Name)
	if in.Repo != "" {
		var err error
		owner, name, err = gh.ParseRepo(in.Repo)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_repo", err.Error())
			return
		}
	}
	if owner == "" || name == "" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_repo", "owner and name are required")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "allow"
	}
	if kind != "allow" && kind != "block" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "kind must be allow or block")
		return
	}
	if err := s.store.AddGitHubRepo(r.Context(), owner, name, kind, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"owner": strings.ToLower(owner), "name": strings.ToLower(name), "kind": kind,
	})
}

func (s *Server) adminRemoveGitHubRepo(w http.ResponseWriter, r *http.Request) {
	owner := chi.URLParam(r, "owner")
	name := chi.URLParam(r, "name")
	if err := s.store.RemoveGitHubRepo(r.Context(), owner, name); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
