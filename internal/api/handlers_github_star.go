package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	gh "github.com/JieteXue/iam-platform/internal/github"
)

func hasScope(scopes, want string) bool {
	for _, s := range strings.FieldsFunc(scopes, func(r rune) bool { return r == ',' || r == ' ' }) {
		if s == want {
			return true
		}
	}
	return false
}

func (s *Server) starAllowed(ctx context.Context, owner, repo string) error {
	kind, err := s.store.GitHubRepoPolicy(ctx, owner, repo)
	if err != nil {
		return err
	}
	if kind == "block" {
		return errRepoBlocked
	}
	if s.githubStarAllowAny || kind == "allow" {
		return nil
	}
	return errRepoNotAllowed
}

func mapGitHubAPIError(err error) error {
	var apiErr *gh.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.Status == http.StatusUnauthorized:
			return errGitHubReconnect
		case apiErr.RateLimited():
			return errGitHubRateLimited
		case apiErr.SSORequired():
			return errGitHubSSORequired
		}
	}
	return err
}

func (s *Server) githubStarred(w http.ResponseWriter, r *http.Request) {
	if !s.githubReady(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	owner, repo, err := gh.ParseRepo(r.URL.Query().Get("repo"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_repo", err.Error())
		return
	}
	if err := s.starAllowed(r.Context(), owner, repo); err != nil {
		s.githubFail(w, r, err)
		return
	}
	token, err := s.githubToken(r.Context(), user.ID)
	if err != nil {
		s.githubFail(w, r, err)
		return
	}
	starred, err := s.github.IsStarred(r.Context(), token, owner, repo)
	if err != nil {
		s.githubFail(w, r, mapGitHubAPIError(err))
		return
	}
	s.store.TouchGitHubLastUsed(r.Context(), user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"starred": starred})
}

func (s *Server) githubStar(w http.ResponseWriter, r *http.Request) {
	s.githubSetStar(w, r, true)
}

func (s *Server) githubUnstar(w http.ResponseWriter, r *http.Request) {
	s.githubSetStar(w, r, false)
}

func (s *Server) githubSetStar(w http.ResponseWriter, r *http.Request, star bool) {
	if !s.githubReady(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	owner := chi.URLParam(r, "owner")
	repo := chi.URLParam(r, "repo")
	if owner == "" || repo == "" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_repo", "repo must be owner/name")
		return
	}
	if star {
		if err := s.starAllowed(r.Context(), owner, repo); err != nil {
			s.githubFail(w, r, err)
			return
		}
	}
	token, err := s.githubToken(r.Context(), user.ID)
	if err != nil {
		s.githubFail(w, r, err)
		return
	}
	action := "GITHUB_UNSTAR"
	if star {
		action = "GITHUB_STAR"
		used, ok, err := s.store.ReserveGitHubStar(r.Context(), user.ID, s.githubStarDailyCap)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			w.Header().Set("Retry-After", "3600")
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error": map[string]any{
					"code":    "star_quota_exceeded",
					"message": errStarQuotaExceeded.Error() + "; it resets at local midnight",
				},
				"limit":               s.githubStarDailyCap,
				"used":                used,
				"retry_after_seconds": 3600,
			})
			s.store.RecordGitHubAudit(r.Context(), user.Username, action, user.ID,
				map[string]any{"repo": owner + "/" + repo, "ok": false, "error": "star_quota_exceeded"})
			return
		}
		err = s.github.Star(r.Context(), token, owner, repo)
	} else {
		err = s.github.Unstar(r.Context(), token, owner, repo)
	}
	if err != nil {
		mapped := mapGitHubAPIError(err)
		s.store.RecordGitHubAudit(r.Context(), user.Username, action, user.ID, map[string]any{"repo": owner + "/" + repo, "ok": false, "error": mapped.Error()})
		s.githubFail(w, r, mapped)
		return
	}
	s.store.TouchGitHubLastUsed(r.Context(), user.ID)
	s.store.RecordGitHubAudit(r.Context(), user.Username, action, user.ID, map[string]any{"repo": owner + "/" + repo, "ok": true})
	writeJSON(w, http.StatusOK, map[string]bool{"starred": star})
}
